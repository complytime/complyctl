// SPDX-License-Identifier: Apache-2.0

//go:build e2e && (linux || darwin)

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/reportpublication"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/provider"
)

const (
	cleanupOldStart = "20200101T000000Z"
	cleanupToken    = "0123456789abcdef0123456789abcdef"
	binaryTimeout   = 20 * time.Second
)

// These wire types deliberately do not reuse the service's outcome types.
type cleanupWire struct {
	SchemaVersion int                   `json:"schema_version"`
	Mode          string                `json:"mode"`
	Workspace     string                `json:"workspace"`
	CapturedTime  time.Time             `json:"captured_time"`
	Cutoff        time.Time             `json:"cutoff"`
	Totals        map[string]wireTotals `json:"totals"`
	Groups        []wireGroup           `json:"groups"`
	RemovedPaths  []string              `json:"removed_paths"`
	Error         json.RawMessage       `json:"error"`
}

type wireTotals struct {
	Deleted     int `json:"deleted"`
	Kept        int `json:"kept"`
	WouldDelete int `json:"would_delete"`
	Partial     int `json:"partial"`
	Failed      int `json:"failed"`
}

type wireGroup struct {
	Status  string `json:"status"`
	Members []struct {
		Path   string `json:"path"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	} `json:"members"`
}

func cleanupWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".complytime"), 0o700))
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	support := access.CheckCleanupSupport()
	require.NoError(t, access.Close())
	require.NoError(t, support,
		"deletion coverage requires supported storage; on Linux run with TMPDIR on tmpfs/ext4")
	return workspace
}

func runCleanup(t *testing.T, workspace string, preview bool) (cleanupWire, error) {
	t.Helper()
	// Refuse to run this destructive test command outside a temporary workspace.
	base, err := filepath.EvalSymlinks(os.TempDir())
	require.NoError(t, err)
	actual, err := filepath.EvalSymlinks(workspace)
	require.NoError(t, err)
	relative, err := filepath.Rel(base, actual)
	require.NoError(t, err)
	require.NotEqual(t, ".", relative)
	require.False(t, filepath.IsAbs(relative) || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)))
	require.DirExists(t, filepath.Join(actual, ".complytime"))

	args := []string{"clean", "--workspace", workspace, "--older-than", "30d", "--format", "json"}
	if preview {
		args = append(args, "--dry-run")
	}
	ctx, cancel := context.WithTimeout(t.Context(), binaryTimeout)
	defer cancel()
	binary := locateBinary(t)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir, cmd.Env = workspace, buildEnv(t.TempDir())
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	require.NoError(t, ctx.Err(), "cleanup timed out: %s", stderr.String())
	if runErr != nil {
		var exit *exec.ExitError
		require.ErrorAs(t, runErr, &exit, stderr.String())
		assert.Equal(t, 1, exit.ExitCode())
	}
	require.Empty(t, stderr.String(), "JSON diagnostics must have one stdout owner")
	var keys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &keys), stdout.String())
	assert.ElementsMatch(t, []string{
		"schema_version", "mode", "workspace", "captured_time", "cutoff",
		"totals", "groups", "exclusions", "removed_paths", "error", "path_bytes",
	}, mapKeys(keys))
	var wire cleanupWire
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &wire))
	assert.Equal(t, 1, wire.SchemaVersion)
	assert.Equal(t, actual, wire.Workspace)
	if runErr == nil || !wire.CapturedTime.IsZero() {
		assert.False(t, wire.CapturedTime.IsZero())
		assert.Equal(t, 30*24*time.Hour, wire.CapturedTime.Sub(wire.Cutoff))
	}
	expectedMode := "execution"
	if preview {
		expectedMode = "preview"
	}
	assert.Equal(t, expectedMode, wire.Mode)
	assert.JSONEq(t, `{}`, string(keys["path_bytes"]))
	if runErr == nil {
		assert.JSONEq(t, `null`, string(wire.Error))
	} else {
		assert.NotEqual(t, "null", string(wire.Error))
	}
	return wire, runErr
}

func mapKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func cleanupEvaluation(t *testing.T, workspace, label, start string) (string, string) {
	t.Helper()
	unit := filepath.Join(".complytime", "opa", "results", label,
		"evaluation-"+start+"-"+cleanupToken)
	proof := filepath.Join(unit, "proof.json")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, unit), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, proof), []byte("retained proof"), 0o600))
	return unit, proof
}

func cleanupReport(t *testing.T, workspace, coordinate string) string {
	t.Helper()
	evaluator := output.NewLegacyEvaluator("release-policy", "target", "",
		map[string]string{"requirement": "control"}, nil, nil,
		[]gemara.MappingReference{{Id: "retained", Title: "Retained evidence"}})
	evaluator.AddTarget([]provider.AssessmentLog{{
		RequirementID: "requirement",
		Steps:         []provider.Step{{Name: "inspect", Result: provider.ResultPassed}},
		Evidence: []provider.Evidence{{ID: "proof", Type: "log",
			CollectedAt: "2020-01-01T00:00:00Z",
			Source:      &provider.EvidenceSource{ReferenceID: "retained", Coordinate: coordinate}}},
	}})
	path, err := evaluator.Write(filepath.Join(workspace, ".complytime", "scan"), "json")
	require.NoError(t, err)
	relative, err := filepath.Rel(workspace, path)
	require.NoError(t, err)
	return relative
}

func cleanupManifest(t *testing.T, workspace string, reports ...string) string {
	t.Helper()
	manifest := reportpublication.Manifest{
		SchemaVersion: 1, ScanID: cleanupToken,
		StartedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	for _, report := range reports {
		data, err := os.ReadFile(filepath.Join(workspace, report))
		require.NoError(t, err)
		format, err := reportpublication.ReportFormat(filepath.ToSlash(report))
		require.NoError(t, err)
		manifest.Reports = append(manifest.Reports, reportpublication.Report{
			Path: filepath.ToSlash(report), Format: format, SHA256: reportpublication.Digest(data),
		})
	}
	data, err := reportpublication.Encode(manifest)
	require.NoError(t, err)
	path := filepath.Join(reportpublication.Directory, cleanupToken+".json")
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(workspace, path)), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, path), data, 0o600))
	return path
}

func cleanupSnapshot(t *testing.T, workspace string) map[string]string {
	t.Helper()
	confined, err := os.OpenRoot(workspace)
	require.NoError(t, err)
	defer func() { require.NoError(t, confined.Close()) }()
	snapshot := make(map[string]string)
	// Ignore coordination bookkeeping, but retain publication bindings.
	for _, root := range []string{".complytime/opa", ".complytime/scan",
		reportpublication.Directory} {
		err := filepath.WalkDir(filepath.Join(workspace, root),
			func(path string, entry fs.DirEntry, walkErr error) error {
				if os.IsNotExist(walkErr) {
					return nil
				}
				if walkErr != nil {
					return walkErr
				}
				relative, err := filepath.Rel(workspace, path)
				if err != nil {
					return err
				}
				if entry.IsDir() {
					snapshot[relative] = "directory"
					return nil
				}
				data, err := confined.ReadFile(relative)
				if err != nil {
					return err
				}
				snapshot[relative] = string(data)
				return nil
			})
		require.NoError(t, err)
	}
	return snapshot
}

func TestE2E_CleanReleaseEligibleGroup(t *testing.T) {
	workspace := cleanupWorkspace(t)
	unit, proof := cleanupEvaluation(t, workspace, "eligible", cleanupOldStart)
	retained, _ := cleanupEvaluation(t, workspace, "future", "20990101T000000Z")
	report := cleanupReport(t, workspace, proof)
	manifest := cleanupManifest(t, workspace, report)
	before := cleanupSnapshot(t, workspace)

	preview, err := runCleanup(t, workspace, true)
	require.NoError(t, err)
	assert.Equal(t, before, cleanupSnapshot(t, workspace))
	assert.Empty(t, preview.RemovedPaths)
	assert.Equal(t, wireTotals{WouldDelete: 1}, preview.Totals["reports"])
	assert.Equal(t, wireTotals{WouldDelete: 1, Kept: 1}, preview.Totals["evaluations"])
	var planned []string
	for _, group := range preview.Groups {
		if group.Status == "would_delete" {
			for _, member := range group.Members {
				assert.Equal(t, "would_delete", member.Status)
				planned = append(planned, member.Path)
			}
		}
	}
	assert.ElementsMatch(t, []string{unit, report, manifest}, planned)

	result, err := runCleanup(t, workspace, false)
	require.NoError(t, err)
	assert.Equal(t, []string{proof, unit, report, manifest}, result.RemovedPaths)
	assert.Equal(t, wireTotals{Deleted: 1}, result.Totals["reports"])
	assert.Equal(t, wireTotals{Deleted: 1, Kept: 1}, result.Totals["evaluations"])
	assert.NoDirExists(t, filepath.Join(workspace, unit))
	assert.NoFileExists(t, filepath.Join(workspace, report))
	assert.NoFileExists(t, filepath.Join(workspace, manifest))
	assert.DirExists(t, filepath.Join(workspace, retained))
}

func TestE2E_CleanReleaseZeroEvaluationLifecycle(t *testing.T) {
	for _, bound := range []bool{true, false} {
		t.Run(map[bool]string{true: "published", false: "legacy"}[bound], func(t *testing.T) {
			workspace := cleanupWorkspace(t)
			evaluator := output.NewEvaluator("empty", "target", "", nil, nil, nil, nil)
			path, err := evaluator.Write(filepath.Join(workspace, ".complytime", "scan"), "json")
			require.NoError(t, err)
			markdown := output.NewMarkdown("empty", evaluator.GemaraLog())
			markdown.SetEmbedEvaluationLog(path)
			md, err := markdown.Write(filepath.Dir(path))
			require.NoError(t, err)
			logPath, err := filepath.Rel(workspace, path)
			require.NoError(t, err)
			mdPath, err := filepath.Rel(workspace, md)
			require.NoError(t, err)
			var manifest string
			if bound {
				manifest = cleanupManifest(t, workspace, logPath, mdPath)
			}
			before := cleanupSnapshot(t, workspace)
			preview, err := runCleanup(t, workspace, true)
			if bound {
				require.NoError(t, err)
				assert.Equal(t, wireTotals{WouldDelete: 2}, preview.Totals["reports"])
			} else {
				require.Error(t, err)
				assert.Contains(t, string(preview.Error), "no establishable evaluation age")
			}
			assert.Equal(t, before, cleanupSnapshot(t, workspace))
			result, err := runCleanup(t, workspace, false)
			if bound {
				require.NoError(t, err)
				assert.Equal(t, []string{logPath, mdPath, manifest}, result.RemovedPaths)
				assert.Equal(t, wireTotals{Deleted: 2}, result.Totals["reports"])
				assert.Equal(t, wireTotals{}, result.Totals["evaluations"])
				for _, removed := range result.RemovedPaths {
					assert.NoFileExists(t, filepath.Join(workspace, removed))
				}
			} else {
				require.Error(t, err)
				assert.Empty(t, result.RemovedPaths)
				assert.Equal(t, before, cleanupSnapshot(t, workspace))
			}
		})
	}
}

func assertCleanupRefused(t *testing.T, workspace, diagnostic string) {
	t.Helper()
	before := cleanupSnapshot(t, workspace)
	for _, preview := range []bool{true, false} {
		result, err := runCleanup(t, workspace, preview)
		require.Error(t, err)
		assert.Contains(t, string(result.Error), diagnostic)
		assert.Empty(t, result.RemovedPaths)
		assert.Equal(t, before, cleanupSnapshot(t, workspace))
	}
}

func assertCleanupRecovered(t *testing.T, workspace, unit string) {
	t.Helper()
	before := cleanupSnapshot(t, workspace)
	preview, err := runCleanup(t, workspace, true)
	require.NoError(t, err)
	assert.Equal(t, wireTotals{WouldDelete: 1}, preview.Totals["evaluations"])
	assert.Equal(t, before, cleanupSnapshot(t, workspace))
	result, err := runCleanup(t, workspace, false)
	require.NoError(t, err)
	assert.Equal(t, wireTotals{Deleted: 1}, result.Totals["evaluations"])
	assert.NoDirExists(t, filepath.Join(workspace, unit))
}

func TestE2E_CleanReleaseMissingReportRecovery(t *testing.T) {
	workspace := cleanupWorkspace(t)
	unit, proof := cleanupEvaluation(t, workspace, "referenced", cleanupOldStart)
	orphan, orphanProof := cleanupEvaluation(t, workspace, "independent", cleanupOldStart)
	report := cleanupReport(t, workspace, proof)
	manifest := cleanupManifest(t, workspace, report)
	require.NoError(t, os.Remove(filepath.Join(workspace, report)))
	assertCleanupRefused(t, workspace, "binds missing report")
	assert.FileExists(t, filepath.Join(workspace, orphanProof), "refusal must be global")

	// This test owns the missing report and can prove it was permanently removed.
	// Remove only its stale binding, never the coordination directory.
	require.NoError(t, os.Remove(filepath.Join(workspace, manifest)))
	preview, err := runCleanup(t, workspace, true)
	require.NoError(t, err)
	assert.Equal(t, wireTotals{WouldDelete: 2}, preview.Totals["evaluations"])
	result, err := runCleanup(t, workspace, false)
	require.NoError(t, err)
	assert.Equal(t, wireTotals{Deleted: 2}, result.Totals["evaluations"])
	assert.NoDirExists(t, filepath.Join(workspace, unit))
	assert.NoDirExists(t, filepath.Join(workspace, orphan))
}

func TestE2E_CleanReleaseActivityRecovery(t *testing.T) {
	workspace := cleanupWorkspace(t)
	unit, _ := cleanupEvaluation(t, workspace, "orphan", cleanupOldStart)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)
	activity, err := access.BeginActivity(workspacecoord.ActivityOptions{
		Operation: workspacecoord.OperationScan, StartedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	record := activity.Path()
	require.NoError(t, access.Close()) // No provider was started; leave only the record.
	assertCleanupRefused(t, workspace, "unresolved workspace activity")
	assert.FileExists(t, record)
	require.Equal(t, filepath.Join(workspace, ".complytime", "coordination", "operations"),
		filepath.Dir(record))
	require.NoError(t, os.Remove(record))
	assertCleanupRecovered(t, workspace, unit)
}

func TestE2E_CleanReleaseSARIFRefusal(t *testing.T) {
	workspace := cleanupWorkspace(t)
	cleanupEvaluation(t, workspace, "orphan", cleanupOldStart)
	dir := filepath.Join(workspace, ".complytime", "scan")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scan-release.sarif.json"),
		[]byte(`{"version":"2.1.0","runs":[{}]}`), 0o600))
	assertCleanupRefused(t, workspace, "SARIF has no originating EvaluationLog/evidence provenance")
}

func TestE2E_CleanReleaseFilesystemContract(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".complytime"), 0o700))
	unit, _ := cleanupEvaluation(t, workspace, "orphan", cleanupOldStart)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspace, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	support := access.CheckCleanupSupport()
	require.NoError(t, access.Close())
	if support != nil {
		require.ErrorIs(t, support, workspacecoord.ErrUnsupportedFilesystem)
		assertCleanupRefused(t, workspace, "unsupported cleanup filesystem")
		t.Log("asserted unsupported-filesystem refusal through the binary")
		return
	}
	// Exercise the real supported fixture rather than skip this contract on
	// ext4/tmpfs/APFS hosts that cannot provide an unsupported writable mount.
	assertCleanupRecovered(t, workspace, unit)
	t.Log("asserted supported-filesystem preview and actual deletion through the binary")
}
