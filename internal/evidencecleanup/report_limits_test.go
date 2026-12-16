// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/reportpublication"
)

// Whitespace keeps the complete JSON report valid without changing its links.
func padManagedReport(t *testing.T, path string, minimum int) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	require.NoError(t, err)
	info, err := file.Stat()
	require.NoError(t, err)
	padding := minimum - int(info.Size())
	require.Positive(t, padding)
	_, err = file.WriteString(strings.Repeat(" ", padding))
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func TestReportLimits_UnknownMembershipRefusesBeforeMutation(t *testing.T) {
	for _, failure := range []string{"oversized", "unreadable"} {
		for _, shared := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/shared=%t", failure, shared), func(t *testing.T) {
				if failure == "unreadable" && os.Geteuid() == 0 {
					t.Skip("root can read files with no read permissions")
				}
				workspace := t.TempDir()
				requirePreviewSupport(t, workspace)
				evaluation := addGroupEvaluation(t, workspace, "opa", "referenced", groupOldStart)
				orphan := addGroupEvaluation(t, workspace, "ampel", "independent", groupOldStart)
				report := addGroupReport(t, workspace, "blocked", filepath.Join(evaluation, "first.json"))
				if shared {
					addGroupReport(t, workspace, "readable", filepath.Join(evaluation, "first.json"))
				}
				path := filepath.Join(workspace, report)
				original, err := os.ReadFile(path)
				require.NoError(t, err)
				if failure == "oversized" {
					padManagedReport(t, path, reportpublication.MaxReportBytes+1)
				}
				before := groupSnapshot(t, workspace)
				restorePermissions := false
				if failure == "unreadable" {
					require.NoError(t, os.Chmod(path, 0))
					restorePermissions = true
					t.Cleanup(func() {
						if restorePermissions {
							assert.NoError(t, os.Chmod(path, 0o600))
						}
					})
				}

				inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
				require.Error(t, err)
				assert.Nil(t, inventory)
				assert.Equal(t, CodeDiscovery, PreviewOutcome(nil, err).Error.Code)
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
				assert.Contains(t, outcome.Error.Paths, report)
				assert.DirExists(t, filepath.Join(workspace, evaluation))
				assert.DirExists(t, filepath.Join(workspace, orphan))
				require.NoError(t, os.Chmod(path, 0o600))
				restorePermissions = false
				assert.Equal(t, before, groupSnapshot(t, workspace))

				// Restoring the complete readable report permits normal cleanup.
				root, err := os.OpenRoot(workspace)
				require.NoError(t, err)
				t.Cleanup(func() { assert.NoError(t, root.Close()) })
				require.NoError(t, root.WriteFile(report, original, 0o600))
				result, err = Run(executionOptions(t, workspace))
				require.NoError(t, err)
				assert.NotNil(t, result)
				assert.NoDirExists(t, filepath.Join(workspace, evaluation))
				assert.NoDirExists(t, filepath.Join(workspace, orphan))
			})
		}
	}
}

func TestReportLimits_LargeKnownMembershipRetainsOnlyItsGroup(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	evaluation := addGroupEvaluation(t, workspace, "opa", "referenced", groupOldStart)
	orphan := addGroupEvaluation(t, workspace, "ampel", "independent", groupOldStart)
	report := addGroupReport(t, workspace, "large", filepath.Join(evaluation, "missing.json"))
	padManagedReport(t, filepath.Join(workspace, report), reportpublication.MaxBytes+1)
	inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
	require.NoError(t, err)
	require.Len(t, inventory.Reports, 1)
	assert.Equal(t, []string{evaluation}, inventory.Reports[0].Evaluations)
	assert.NotEmpty(t, inventory.Reports[0].Reasons)
	before := groupSnapshot(t, workspace)
	preview, err := Preview(previewOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	require.NotNil(t, preview)
	assert.Equal(t, 1, *PreviewOutcome(preview, err).Totals.Evaluations.WouldDelete)
	assert.Equal(t, before, groupSnapshot(t, workspace))
	result, err := Run(executionOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	require.NotNil(t, result)
	assert.NoDirExists(t, filepath.Join(workspace, orphan))
	assert.DirExists(t, filepath.Join(workspace, evaluation))
	assert.FileExists(t, filepath.Join(workspace, report))
}

func TestReportLimits_LargeEligibleReportDoesNotRequireRetention(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	evaluation := addGroupEvaluation(t, workspace, "opa", "eligible", groupOldStart)
	report := addGroupReport(t, workspace, "large", filepath.Join(evaluation, "first.json"))
	padManagedReport(t, filepath.Join(workspace, report), reportpublication.MaxBytes+1)

	preview, err := Preview(previewOptions(t, workspace))
	require.NoError(t, err)
	outcome := PreviewOutcome(preview, nil)
	assert.Equal(t, 1, *outcome.Totals.Reports.WouldDelete)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.WouldDelete)
	result, err := Run(executionOptions(t, workspace))
	require.NoError(t, err)
	assert.Nil(t, ExecutionOutcome(result, nil).Error)
	assert.NoFileExists(t, filepath.Join(workspace, report))
	assert.NoDirExists(t, filepath.Join(workspace, evaluation))
}
