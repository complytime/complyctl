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

	"github.com/complytime/complyctl/internal/reportpublication"
)

func TestPublication_RechecksBoundBytesBeforeLossAndMetadataUnlink(t *testing.T) {
	for _, when := range []string{"before-first-unlink", "after-reports"} {
		t.Run(when, func(t *testing.T) {
			workspace, reports, metadata := zeroPublicationFixture(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			mutate := func(path string) {
				t.Helper()
				absolute := filepath.Join(workspace, path)
				info, err := os.Stat(absolute)
				require.NoError(t, err)
				data, err := os.ReadFile(absolute)
				require.NoError(t, err)
				// Keep inode, mode, length and mtime: only the content hash can
				// distinguish this same-size external change.
				if path == metadata {
					data = []byte(strings.Replace(string(data), `"schema_version":1`, `"schema_version":2`, 1))
				} else {
					data = []byte(strings.Replace(string(data), "failed", "failex", 1))
				}
				writePublicationFixture(t, workspace, path, data, info.Mode().Perm())
				require.NoError(t, os.Chtimes(absolute, info.ModTime(), info.ModTime()))
			}
			result, err := runPrepared(t, workspace, func(root *os.File, path string, info os.FileInfo) (*removal, error) {
				r, err := prepareRemoval(root, path, info)
				if err != nil {
					return nil, err
				}
				if when == "before-first-unlink" && path == metadata {
					mutate(reports[0])
				}
				if when == "after-reports" && path == reports[1] {
					r.unlink = func(parent *os.File, name string, directory bool) error {
						if err := unlinkRemovalEntry(parent, name, directory); err != nil {
							return err
						}
						mutate(metadata)
						return nil
					}
				}
				return r, nil
			})
			require.ErrorContains(t, err, "hash changed")
			outcome := ExecutionOutcome(result, err)
			if when == "before-first-unlink" {
				assert.Empty(t, outcome.RemovedPaths)
			} else {
				assert.Equal(t, reports, outcome.RemovedPaths)
			}
			assert.FileExists(t, filepath.Join(workspace, metadata))
		})
	}
}

func TestOutcome_GlobalInventoryDetailIsNotMultiplied(t *testing.T) {
	const count = 256
	message := "distinct-global-detail-" + strings.Repeat("x", 128<<10)
	inventory := &ReportInventory{}
	for i := range count {
		inventory.Reports = append(inventory.Reports, ManagedReport{Path: fmt.Sprintf(".complytime/scan/evaluation-log-%d.json", i)})
	}
	failure := errors.New(message)
	err := observeInventory(failure, inventory)
	for _, outcome := range []Outcome{PreviewOutcome(nil, err), ExecutionOutcome(nil, err)} {
		assert.ErrorIs(t, err, failure)
		assert.Nil(t, outcome.Totals)
		require.Len(t, outcome.Groups, count)
		for _, group := range outcome.Groups {
			assert.Nil(t, group.Error)
			require.Len(t, group.Members, 1)
			member := group.Members[0]
			assert.Nil(t, member.Error)
			assert.Equal(t, []Reason{{Code: CodeDiscovery, Message: "inventory incomplete; see /error",
				Paths: []string{member.Path}, SharedError: true}}, member.Reasons)
		}
		data, encodeErr := json.Marshal(outcome)
		require.NoError(t, encodeErr)
		assert.Less(t, len(data), 3*len(message)+count*1000)
		assert.Contains(t, string(data), message)
	}
}

func TestPublication_CannotLaunderNonzeroBadReferencesOrSARIF(t *testing.T) {
	for _, variant := range []string{"nonzero-no-units", "unresolved", "sarif", "null-evaluations"} {
		t.Run(variant, func(t *testing.T) {
			fixture := newReportFixture(t, "ampel")
			requirePreviewSupport(t, fixture.workspace)
			if variant == "nonzero-no-units" {
				fixture.evaluator = fixtureEvaluator("policy", "target", "")
			}
			path, err := fixture.evaluator.Write(fixture.dir, "json")
			require.NoError(t, err)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			switch variant {
			case "unresolved":
				data = []byte(strings.ReplaceAll(string(data), `"retained"`, `"missing"`))
			case "sarif":
				path = filepath.Join(fixture.dir, "scan-test.sarif.json")
				data = []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"complyctl"}}}]}`)
			case "null-evaluations":
				data = []byte(`{"metadata":{"id":"p","type":"EvaluationLog"},"result":0,"target":{"id":"t"},"evaluations":null}`)
			}
			relativeOutput, err := filepath.Rel(fixture.workspace, path)
			require.NoError(t, err)
			writePublicationFixture(t, fixture.workspace, relativeOutput, data, 0o600)
			if variant == "unresolved" {
				require.NoError(t, os.Remove(filepath.Join(fixture.workspace, fixture.coordinate)))
			}
			relative, err := filepath.Rel(fixture.workspace, path)
			require.NoError(t, err)
			format, err := reportpublication.ReportFormat(relative)
			require.NoError(t, err)
			m := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("a", 32),
				StartedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), Reports: []reportpublication.Report{{
					Path: relative, Format: format, SHA256: reportpublication.Digest(data)}}}
			encoded, err := reportpublication.Encode(m)
			require.NoError(t, err)
			meta := filepath.Join(fixture.workspace, reportpublication.Directory, m.ScanID+".json")
			require.NoError(t, os.MkdirAll(filepath.Dir(meta), 0o700))
			require.NoError(t, os.WriteFile(meta, encoded, 0o600))
			before := groupSnapshot(t, fixture.workspace)
			_, err = Preview(previewOptions(t, fixture.workspace))
			assert.Error(t, err)
			_, err = Run(executionOptions(t, fixture.workspace))
			assert.Error(t, err)
			assert.Equal(t, before, groupSnapshot(t, fixture.workspace))
		})
	}
}

func TestValidatePublicationReport_RealFormatsAndFailures(t *testing.T) {
	fixture := newReportFixture(t, "ampel")
	paths := writeFixtureVariants(t, fixture)
	formats := []string{reportpublication.FormatYAML, reportpublication.FormatJSON,
		reportpublication.FormatMarkdown, reportpublication.FormatOSCAL}
	for i, path := range paths {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NoError(t, ValidatePublicationReport(formats[i], data))
		assert.Error(t, ValidatePublicationReport(formats[i], []byte("incomplete")))
	}
	assert.NoError(t, ValidatePublicationReport(reportpublication.FormatSARIF, []byte(`{"version":"2.1.0","runs":[]}`)))
	assert.Error(t, ValidatePublicationReport(reportpublication.FormatSARIF, []byte("{")))
	assert.Error(t, ValidatePublicationReport("unknown", nil))
}

func TestPublication_NonzeroAgeAndEvidenceReportMetadataOrder(t *testing.T) {
	f := newExecutionFixture(t)
	m := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("d", 32),
		StartedAt: previewOptions(t, f.workspace).Clock.Now().Add(time.Hour)}
	for _, path := range f.reports {
		data, err := os.ReadFile(filepath.Join(f.workspace, path))
		require.NoError(t, err)
		m.Reports = append(m.Reports, reportpublication.Report{Path: path,
			Format: reportpublication.FormatJSON, SHA256: reportpublication.Digest(data)})
	}
	data, err := reportpublication.Encode(m)
	require.NoError(t, err)
	metadata := filepath.Join(reportpublication.Directory, m.ScanID+".json")
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(f.workspace, metadata)), 0o700))
	writePublicationFixture(t, f.workspace, metadata, data, 0o600)
	result, err := runPrepared(t, f.workspace, func(root *os.File, path string, identity os.FileInfo) (*removal, error) {
		r, err := prepareRemoval(root, path, identity)
		if err != nil {
			return nil, err
		}
		if path == metadata {
			r.unlink = func(parent *os.File, name string, directory bool) error {
				for _, unit := range f.evaluations {
					assert.NoDirExists(t, filepath.Join(f.workspace, unit))
				}
				for _, report := range f.reports {
					assert.NoFileExists(t, filepath.Join(f.workspace, report))
				}
				return unlinkRemovalEntry(parent, name, directory)
			}
		}
		return r, nil
	})
	require.NoError(t, err, "nonzero reports keep unit-based age even when publication start is future")
	outcome := ExecutionOutcome(result, nil)
	assert.Equal(t, 3, *outcome.Totals.Reports.Deleted)
	assert.Equal(t, 3, *outcome.Totals.Evaluations.Deleted)
	assert.Equal(t, metadata, outcome.RemovedPaths[len(outcome.RemovedPaths)-1])
	assert.DirExists(t, filepath.Join(f.workspace, reportpublication.Directory))
}

func TestPublication_UnclaimedPartialCannotBeHiddenAndLocalizedHashKeepsOrphanIndependent(t *testing.T) {
	for _, variant := range []string{"unclaimed-partial", "localized-hash"} {
		t.Run(variant, func(t *testing.T) {
			workspace, reports, _ := zeroPublicationFixture(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			orphan := addGroupEvaluation(t, workspace, "opa", "independent", groupOldStart)
			if variant == "unclaimed-partial" {
				writePublicationFixture(t, workspace, filepath.Join(reportDirectory, "evaluation-log-partial.json"), []byte("{"), 0o600)
			} else {
				data, err := os.ReadFile(filepath.Join(workspace, reports[0]))
				require.NoError(t, err)
				writePublicationFixture(t, workspace, reports[0], append(data, '\n'), 0o600)
			}
			before := groupSnapshot(t, workspace)
			preview, err := Preview(previewOptions(t, workspace))
			require.Error(t, err)
			assert.Equal(t, before, groupSnapshot(t, workspace))
			if variant == "unclaimed-partial" {
				assert.Nil(t, preview, "an unclaimed partial remains unbounded inventory failure")
				result, err := Run(executionOptions(t, workspace))
				require.Error(t, err)
				assert.Nil(t, result)
				assert.Equal(t, before, groupSnapshot(t, workspace))
			} else {
				require.NotNil(t, preview)
				wire := PreviewOutcome(preview, err)
				assert.Equal(t, 1, *wire.Totals.Evaluations.WouldDelete)
				result, err := Run(executionOptions(t, workspace))
				require.Error(t, err)
				require.NotNil(t, result)
				assert.NoDirExists(t, filepath.Join(workspace, orphan))
				for _, report := range reports {
					assert.FileExists(t, filepath.Join(workspace, report))
				}
			}
		})
	}
}
