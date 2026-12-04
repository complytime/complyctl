// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"encoding/json"
	"errors"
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
	eval := output.NewEvaluator("failed", "target", nil, nil, nil, nil)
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
	eval := output.NewEvaluator("failed", "target", nil, nil, nil, nil)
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
