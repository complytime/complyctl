// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/reportpublication"
)

func zeroPublicationFixture(t *testing.T, start time.Time) (string, []string, string) {
	t.Helper()
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	dir := filepath.Join(workspace, reportDirectory)
	eval := output.NewEvaluator("failed", "target", "", nil, nil, nil, nil)
	log, err := eval.Write(dir, "json")
	require.NoError(t, err)
	md := output.NewMarkdown("failed", eval.GemaraLog())
	md.SetEmbedEvaluationLog(log)
	markdown, err := md.Write(dir)
	require.NoError(t, err)
	paths := []string{log, markdown}
	m := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("a", 32), StartedAt: start}
	for i, path := range paths {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		relative, err := filepath.Rel(workspace, path)
		require.NoError(t, err)
		paths[i] = relative
		format, err := reportpublication.ReportFormat(relative)
		require.NoError(t, err)
		m.Reports = append(m.Reports, reportpublication.Report{Path: relative,
			Format: format, SHA256: reportpublication.Digest(data)})
	}
	metadata := filepath.Join(reportpublication.Directory, m.ScanID+".json")
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(workspace, metadata)), 0o700))
	data, err := reportpublication.Encode(m)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(workspace, metadata), data, 0o600))
	return workspace, paths, metadata
}

func TestPublication_ZeroReportsExpireAndOrphansStayIndependent(t *testing.T) {
	start := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	workspace, paths, metadata := zeroPublicationFixture(t, start)
	orphan := addGroupEvaluation(t, workspace, "opa", "orphan", "20261118T120000Z")
	before := groupSnapshot(t, workspace)
	preview, err := Preview(previewOptions(t, workspace))
	require.NoError(t, err)
	assert.Equal(t, before, groupSnapshot(t, workspace), "preview is read-only")
	outcome := PreviewOutcome(preview, nil)
	assert.Equal(t, 2, *outcome.Totals.Reports.WouldDelete)
	assert.Zero(t, *outcome.Totals.Evaluations.WouldDelete)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.Kept)
	result, err := Run(executionOptions(t, workspace))
	require.NoError(t, err)
	wire := ExecutionOutcome(result, nil)
	assert.Equal(t, 2, *wire.Totals.Reports.Deleted)
	assert.Zero(t, *wire.Totals.Evaluations.Deleted)
	assert.Equal(t, append(paths, metadata), wire.RemovedPaths)
	assert.DirExists(t, filepath.Join(workspace, orphan))
	assert.NoFileExists(t, filepath.Join(workspace, metadata))
	data, err := json.Marshal(wire)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"kind":"metadata"`)
}

func TestPublication_AgeAndInvalidBindingControls(t *testing.T) {
	clock := previewOptions(t, t.TempDir()).Clock.Now()
	cutoff := clock.Add(-30 * 24 * time.Hour)
	for name, start := range map[string]time.Time{"cutoff": cutoff, "future": clock.Add(time.Hour), "newer": clock} {
		t.Run(name, func(t *testing.T) {
			workspace, _, _ := zeroPublicationFixture(t, start)
			result, err := Preview(previewOptions(t, workspace))
			require.NoError(t, err)
			assert.Zero(t, *PreviewOutcome(result, nil).Totals.Reports.WouldDelete)
		})
	}
	for _, failure := range []string{"legacy", "hash", "missing", "malformed", "unknown-schema", "symlink", "hardlink", "overlap", "invalid-byte-name"} {
		t.Run(failure, func(t *testing.T) {
			workspace, paths, metadata := zeroPublicationFixture(t, cutoff.Add(-time.Hour))
			meta := filepath.Join(workspace, metadata)
			switch failure {
			case "invalid-byte-name":
				writePublicationFixture(t, workspace, filepath.Join(reportpublication.Directory, "invalid_\xff.json"), []byte("{}"), 0o600)
			case "legacy":
				require.NoError(t, os.Remove(meta))
			case "hash":
				file, err := os.OpenFile(filepath.Join(workspace, paths[0]), os.O_APPEND|os.O_WRONLY, 0)
				require.NoError(t, err)
				_, err = file.WriteString("\n")
				require.NoError(t, err)
				require.NoError(t, file.Close())
			case "missing":
				require.NoError(t, os.Remove(filepath.Join(workspace, paths[0])))
			case "malformed":
				require.NoError(t, os.WriteFile(meta, []byte(`{"schema_version":`), 0o600))
			case "unknown-schema":
				data, err := os.ReadFile(meta)
				require.NoError(t, err)
				writePublicationFixture(t, workspace, metadata, []byte(strings.Replace(string(data), `"schema_version":1`, `"schema_version":2`, 1)), 0o600)
			case "symlink", "hardlink":
				copy := filepath.Join(workspace, "outside")
				require.NoError(t, os.Rename(meta, copy))
				if failure == "symlink" {
					require.NoError(t, os.Symlink(copy, meta))
				} else {
					require.NoError(t, os.Link(copy, meta))
				}
			case "overlap":
				data, err := os.ReadFile(meta)
				require.NoError(t, err)
				id := strings.Repeat("b", 32)
				data = []byte(strings.Replace(string(data), strings.Repeat("a", 32), id, 1))
				writePublicationFixture(t, workspace, filepath.Join(reportpublication.Directory, id+".json"), data, 0o600)
			}
			before := groupSnapshot(t, workspace)
			_, err := Preview(previewOptions(t, workspace))
			require.Error(t, err)
			_, err = Run(executionOptions(t, workspace))
			require.Error(t, err)
			if failure == "invalid-byte-name" {
				wire := ExecutionOutcome(nil, err)
				assert.Contains(t, wire.PathBytes, "/error/paths/0", "metadata failure paths retain original bytes")
			}
			assert.Equal(t, before, groupSnapshot(t, workspace))
		})
	}
}

func TestPublication_ZeroYAMLHasTheSameNarrowAgeAuthority(t *testing.T) {
	workspace, paths, metadata := zeroPublicationFixture(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	eval := output.NewEvaluator("failed", "target", "", nil, nil, nil, nil)
	yamlPath, err := eval.Write(filepath.Join(workspace, reportDirectory), "yaml")
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(workspace, metadata))
	require.NoError(t, err)
	manifest, err := reportpublication.Parse(data)
	require.NoError(t, err)
	yamlData, err := os.ReadFile(yamlPath)
	require.NoError(t, err)
	relative, err := filepath.Rel(workspace, yamlPath)
	require.NoError(t, err)
	manifest.Reports[0] = reportpublication.Report{Path: relative,
		Format: reportpublication.FormatYAML, SHA256: reportpublication.Digest(yamlData)}
	require.NoError(t, os.Remove(filepath.Join(workspace, paths[0])))
	encoded, err := reportpublication.Encode(*manifest)
	require.NoError(t, err)
	writePublicationFixture(t, workspace, metadata, encoded, 0o600)
	preview, err := Preview(previewOptions(t, workspace))
	require.NoError(t, err)
	assert.Equal(t, 2, *PreviewOutcome(preview, nil).Totals.Reports.WouldDelete)
}

func TestPublication_ManifestReadRetainsEightMiBLimit(t *testing.T) {
	workspace, _, metadata := zeroPublicationFixture(t,
		time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	orphan := addGroupEvaluation(t, workspace, "ampel", "independent", groupOldStart)
	padManagedReport(t, filepath.Join(workspace, metadata), reportpublication.MaxBytes+1)
	before := groupSnapshot(t, workspace)
	dir, err := os.Open(filepath.Join(workspace, reportpublication.Directory))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, dir.Close()) })
	data, identity, err := readBoundedInventoryFile(dir, filepath.Base(metadata),
		reportpublication.MaxBytes)
	require.ErrorContains(t, err, "inventory file byte limit exceeded")
	assert.Nil(t, data)
	assert.Nil(t, identity)

	inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
	require.ErrorContains(t, err,
		fmt.Sprintf("inventory file byte limit exceeded (%d bytes)", reportpublication.MaxBytes))
	assert.Nil(t, inventory, "reject during the bounded read, not only during manifest parsing")
	preview, err := Preview(previewOptions(t, workspace))
	require.Error(t, err)
	assert.Nil(t, preview)
	assert.Equal(t, CodeDiscovery, PreviewOutcome(preview, err).Error.Code)
	result, err := Run(executionOptions(t, workspace))
	require.Error(t, err)
	assert.Nil(t, result)
	outcome := ExecutionOutcome(result, err)
	assert.Equal(t, CodeDiscovery, outcome.Error.Code)
	assert.Empty(t, outcome.RemovedPaths)
	assert.DirExists(t, filepath.Join(workspace, orphan))
	assert.Equal(t, before, groupSnapshot(t, workspace))
}

func TestPublication_MissingBoundReportRefusesInventory(t *testing.T) {
	workspace := t.TempDir()
	evaluation := addGroupEvaluation(t, workspace, "ampel", "solo", groupOldStart)
	report := addGroupReport(t, workspace, "solo", filepath.Join(evaluation, "first.json"))
	metadata := writeBoundPublication(t, workspace, report, strings.Repeat("e", 32))
	require.NoError(t, os.Remove(filepath.Join(workspace, report)))

	_, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "binds missing report")
	assert.Contains(t, err.Error(), report)
	outcome := PreviewOutcome(nil, err)
	require.NotNil(t, outcome.Error)
	assert.Equal(t, CodeDiscovery, outcome.Error.Code)
	assert.Contains(t, outcome.Error.Paths,
		filepath.Join(reportpublication.Directory, strings.Repeat("e", 32)+".json"))
	assert.FileExists(t, filepath.Join(workspace, metadata))
}

func TestPublication_MissingBoundReportRetainsEvidenceUntilManifestRemoved(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	evaluation := addGroupEvaluation(t, workspace, "ampel", "solo", groupOldStart)
	report := addGroupReport(t, workspace, "solo", filepath.Join(evaluation, "first.json"))
	metadata := writeBoundPublication(t, workspace, report, strings.Repeat("e", 32))
	require.NoError(t, os.Remove(filepath.Join(workspace, report)))
	before := groupSnapshot(t, workspace)

	preview, err := Preview(previewOptions(t, workspace))
	require.Error(t, err)
	assert.Nil(t, preview)
	assert.Contains(t, err.Error(), "binds missing report")
	assert.Contains(t, err.Error(), report)
	assert.Equal(t, CodeDiscovery, PreviewOutcome(nil, err).Error.Code)
	assert.Equal(t, before, groupSnapshot(t, workspace), "preview is read-only")

	result, err := Run(executionOptions(t, workspace))
	require.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "binds missing report")
	assert.Contains(t, err.Error(), report)
	assert.Equal(t, CodeDiscovery, ExecutionOutcome(nil, err).Error.Code)
	assert.Equal(t, before, groupSnapshot(t, workspace), "inventory refusal precedes mutation")
	assert.DirExists(t, filepath.Join(workspace, evaluation))
	assert.FileExists(t, filepath.Join(workspace, metadata))

	// A confirmed-permanent missing report is recovered by removing only the
	// stale manifest. A fresh inventory then classifies the now-orphan
	// evaluation through the normal age and group rules.
	require.NoError(t, os.Remove(filepath.Join(workspace, metadata)))
	result, err = Run(executionOptions(t, workspace))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NoDirExists(t, filepath.Join(workspace, evaluation))
}

func TestPublication_BoundedFormatAndClaimBlockersKeepIndependentOrphan(t *testing.T) {
	for _, variant := range []string{"format-mismatch", "claim-conflict"} {
		t.Run(variant, func(t *testing.T) {
			workspace, reports, metadata := zeroPublicationFixture(t,
				time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			orphan := addGroupEvaluation(t, workspace, "opa", "independent", groupOldStart)
			data, err := os.ReadFile(filepath.Join(workspace, metadata))
			require.NoError(t, err)
			manifest, err := reportpublication.Parse(data)
			require.NoError(t, err)

			switch variant {
			case "format-mismatch":
				// Valid YAML stored at a .json path clears the report's
				// publication format, so the manifest's JSON claim no longer
				// matches. Update the hash so only the format is disputed.
				eval := output.NewEvaluator("failed", "target", "", nil, nil, nil, nil)
				yamlPath, err := eval.Write(t.TempDir(), "yaml")
				require.NoError(t, err)
				yamlData, err := os.ReadFile(yamlPath)
				require.NoError(t, err)
				writePublicationFixture(t, workspace, reports[0], yamlData, 0o600)
				manifest.Reports[0].SHA256 = reportpublication.Digest(yamlData)
			case "claim-conflict":
				second := reportpublication.Manifest{
					SchemaVersion: 1,
					ScanID:        strings.Repeat("b", 32),
					StartedAt:     manifest.StartedAt,
					Reports:       []reportpublication.Report{manifest.Reports[0]},
				}
				encoded, err := reportpublication.Encode(second)
				require.NoError(t, err)
				writePublicationFixture(t, workspace,
					filepath.Join(reportpublication.Directory, second.ScanID+".json"), encoded, 0o600)
			}

			encoded, err := reportpublication.Encode(*manifest)
			require.NoError(t, err)
			writePublicationFixture(t, workspace, metadata, encoded, 0o600)

			before := groupSnapshot(t, workspace)
			preview, err := Preview(previewOptions(t, workspace))
			require.ErrorIs(t, err, ErrPreflightBlocked)
			require.NotNil(t, preview)
			wantReason := "publication format does not match report content"
			if variant == "claim-conflict" {
				wantReason = "conflicting publication report claims"
			}
			assert.Contains(t, err.Error(), wantReason)
			assert.Equal(t, before, groupSnapshot(t, workspace), "preview is read-only")
			assert.Equal(t, 1, *PreviewOutcome(preview, err).Totals.Evaluations.WouldDelete)

			result, err := Run(executionOptions(t, workspace))
			require.ErrorIs(t, err, ErrPreflightBlocked)
			require.NotNil(t, result)
			assert.Contains(t, err.Error(), wantReason)
			assert.NoDirExists(t, filepath.Join(workspace, orphan))
			for _, report := range reports {
				assert.FileExists(t, filepath.Join(workspace, report))
			}
			assert.FileExists(t, filepath.Join(workspace, metadata))
		})
	}
}

// writeBoundPublication writes a valid manifest binding one managed report and
// returns the workspace-relative metadata path.
func writeBoundPublication(t *testing.T, workspace, report, scanID string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workspace, report))
	require.NoError(t, err)
	format, err := reportpublication.ReportFormat(report)
	require.NoError(t, err)
	manifest := reportpublication.Manifest{
		SchemaVersion: 1,
		ScanID:        scanID,
		StartedAt:     time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC),
		Reports: []reportpublication.Report{{
			Path: report, Format: format, SHA256: reportpublication.Digest(data),
		}},
	}
	encoded, err := reportpublication.Encode(manifest)
	require.NoError(t, err)
	metadata := filepath.Join(reportpublication.Directory, manifest.ScanID+".json")
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(workspace, metadata)), 0o700))
	writePublicationFixture(t, workspace, metadata, encoded, 0o600)
	return metadata
}

func writePublicationFixture(t *testing.T, workspace, path string, data []byte, mode os.FileMode) {
	t.Helper()
	root, err := os.OpenRoot(workspace)
	require.NoError(t, err)
	defer func() { require.NoError(t, root.Close()) }()
	require.NoError(t, root.WriteFile(path, data, mode))
}

func TestPublication_MetadataLastAndPartialFailure(t *testing.T) {
	for _, at := range []string{"report", "metadata"} {
		t.Run(at, func(t *testing.T) {
			workspace, paths, metadata := zeroPublicationFixture(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			failure := errors.New("injected publication unlink")
			result, err := runPrepared(t, workspace, func(root *os.File, path string, info os.FileInfo) (*removal, error) {
				r, err := prepareRemoval(root, path, info)
				if err != nil {
					return nil, err
				}
				r.unlink = func(parent *os.File, name string, directory bool) error {
					if at == "metadata" && path == metadata || at == "report" && path == paths[1] {
						return failure
					}
					return unlinkRemovalEntry(parent, name, directory)
				}
				return r, nil
			})
			require.ErrorIs(t, err, failure)
			assert.FileExists(t, filepath.Join(workspace, metadata))
			wire := ExecutionOutcome(result, err)
			assert.Equal(t, paths[:map[string]int{"report": 1, "metadata": 2}[at]], wire.RemovedPaths)
			assert.Equal(t, MemberMetadata, findExecutionMember(t, result, metadata).Kind)
			assert.Equal(t, 0, *wire.Totals.Evaluations.Deleted)
		})
	}
}
