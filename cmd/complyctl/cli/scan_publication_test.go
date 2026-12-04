// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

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

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/reportpublication"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/provider"
)

func readScanPublication(t *testing.T, workspace string) reportpublication.Manifest {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(workspace, reportpublication.Directory))
	require.NoError(t, err)
	var manifest *reportpublication.Manifest
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(workspace, reportpublication.Directory, entry.Name()))
		require.NoError(t, err)
		parsed, err := reportpublication.Parse(data)
		require.NoError(t, err)
		require.Nil(t, manifest, "one protected policy operation publishes one manifest")
		manifest = parsed
	}
	require.NotNil(t, manifest)
	for _, report := range manifest.Reports {
		data, err := os.ReadFile(filepath.Join(workspace, report.Path))
		require.NoError(t, err)
		assert.Equal(t, report.SHA256, reportpublication.Digest(data))
	}
	return *manifest
}

func TestScanPublication_RealProviderAndSingleActivityCapture(t *testing.T) {
	for _, mode := range []string{"", "scan-zero-handled"} {
		t.Run(mode, func(t *testing.T) {
			root, workspace := setupCoordHost(t)
			requireCleanSupport(t, workspace)
			listener := coordListener(t)
			cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan, mode, listener.Addr().String())
			var activity struct {
				ID        string    `json:"id"`
				StartedAt time.Time `json:"started_at"`
			}
			for _, stage := range []string{"startup", "generate", "scan", "shutdown"} {
				conn := awaitCoordStage(t, listener, stage)
				assertCoordActive(t, workspace, workspacecoord.OperationScan)
				if stage == "startup" {
					entries, err := os.ReadDir(coordRecords(workspace))
					require.NoError(t, err)
					data, err := os.ReadFile(filepath.Join(coordRecords(workspace), entries[0].Name()))
					require.NoError(t, err)
					require.NoError(t, json.Unmarshal(data, &activity))
				}
				assert.NoDirExists(t, filepath.Join(workspace, reportpublication.Directory), "manifest commits only after provider shutdown")
				releaseCoordStage(t, conn)
			}
			err := cmd.Wait()
			if mode == "" {
				require.NoError(t, err, logs.String())
			} else {
				require.Error(t, err)
				assert.Contains(t, logs.String(), "handled zero-evaluation scan failure")
			}
			assertCoordResolved(t, workspace, false)
			manifest := readScanPublication(t, workspace)
			assert.Equal(t, activity.ID, manifest.ScanID)
			assert.Equal(t, activity.StartedAt, manifest.StartedAt)
			require.Len(t, manifest.Reports, 2)
			assert.Equal(t, reportpublication.FormatJSON, manifest.Reports[0].Format)
			assert.Equal(t, reportpublication.FormatMarkdown, manifest.Reports[1].Format)
			if mode == "" {
				return
			} // Nonzero inline assessments keep their old no-age rule.
			orphan := addCleanEvaluation(t, workspace, "orphan", cleanTestStart)
			clock := cleanClock(func() time.Time { return manifest.StartedAt.Add(31 * 24 * time.Hour) })
			before := snapshotCleanWorkspace(t, workspace)
			preview, err := evidencecleanup.Preview(evidencecleanup.PreviewOptions{
				Workspace: workspace, OlderThan: "30d", Clock: clock})
			require.NoError(t, err)
			assert.Equal(t, 2, *evidencecleanup.PreviewOutcome(preview, nil).Totals.Reports.WouldDelete)
			assertCleanWorkspaceUnchanged(t, workspace, before)
			result, err := evidencecleanup.Run(evidencecleanup.Options{Workspace: workspace, OlderThan: "30d", Clock: clock})
			require.NoError(t, err)
			wire := evidencecleanup.ExecutionOutcome(result, nil)
			assert.Equal(t, 2, *wire.Totals.Reports.Deleted)
			assert.Equal(t, 1, *wire.Totals.Evaluations.Deleted)
			assert.NoDirExists(t, filepath.Join(workspace, orphan))
			assert.Equal(t, filepath.Join(reportpublication.Directory, manifest.ScanID+".json"), wire.RemovedPaths[len(wire.RemovedPaths)-1])
		})
	}
}

func TestScanPublication_SharedScansOverlapWithoutStartupRestriction(t *testing.T) {
	workspace := t.TempDir()
	firstReady := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- withProviderOperation(workspace, workspacecoord.OperationScan, func(op *providerOperation) error {
			close(firstReady)
			<-release
			return nil
		})
	}()
	<-firstReady
	err := withProviderOperation(workspace, workspacecoord.OperationScan, func(op *providerOperation) error {
		entries, err := os.ReadDir(coordRecords(workspace))
		if err != nil {
			return err
		}
		assert.Len(t, entries, 2, "a prior/live activity must not add a scan startup restriction")
		cleanup, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
		assert.Nil(t, cleanup)
		assert.ErrorIs(t, err, workspacecoord.ErrBusy)
		return nil
	})
	close(release)
	require.NoError(t, err)
	require.NoError(t, <-done)
	assertCoordResolved(t, workspace, false)
}

func TestScanPublication_SecondaryWarningAndMetadataFailurePolicies(t *testing.T) {
	original := writeOSCALReport
	t.Cleanup(func() { writeOSCALReport = original })
	writeOSCALReport = func(*output.Evaluator, string) (string, error) {
		return "", errors.New("injected secondary format failure")
	}
	for _, metadataFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "warning-only", true: "metadata-failure"}[metadataFailure], func(t *testing.T) {
			workspace := t.TempDir()
			err := withProviderOperation(workspace, workspacecoord.OperationScan, func(op *providerOperation) error {
				// A successful evaluated scan plus unsupported secondary format
				// preserves its warning-only exit, while the successful log binds.
				eval := output.NewEvaluator("policy", "target", nil, nil, nil, nil)
				eval.AddTarget([]provider.AssessmentLog{{RequirementID: "requirement",
					Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}}}})
				if metadataFailure {
					require.NoError(t, os.WriteFile(filepath.Join(workspace, ".complytime", "coordination", "report-publications"), []byte("blocked"), 0o600))
				}
				return writeScanReports([]string{complytime.OutputFormatOSCAL}, complytime.EvalLogFormatJSON,
					eval, filepath.Join(workspace, ".complytime", "scan"), "policy", op.publication)
			})
			if metadataFailure {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "publish report metadata")
			} else {
				require.NoError(t, err)
				assert.Len(t, readScanPublication(t, workspace).Reports, 1)
			}
			assertCoordResolved(t, workspace, false)
		})
	}
}

func TestCleanupReportedMarker_PreservesCausesAndRejectsWriterFailure(t *testing.T) {
	cause := &os.PathError{Op: "unlink", Path: "kept", Err: os.ErrPermission}
	o := &cleanOptions{format: "json"}
	mode := evidencecleanup.ModeExecution
	outcome := evidencecleanup.NewOutcome(&mode)
	outcome.Error = evidencecleanup.DescribeError(cause, evidencecleanup.CodeRemoval)
	var buffer strings.Builder
	err := cleanError(o.writeOutcome(&buffer, outcome, cause))
	assert.True(t, CleanupDiagnosticsReported(err))
	assert.ErrorIs(t, err, os.ErrPermission)
	var underlying *os.PathError
	assert.ErrorAs(t, err, &underlying)
	assert.Same(t, cause, underlying)
	writer := errors.New("output unavailable")
	err = o.writeOutcome(cleanFailWriter{err: writer}, outcome, cause)
	assert.False(t, CleanupDiagnosticsReported(err))
	assert.ErrorIs(t, err, writer)
	assert.ErrorIs(t, err, os.ErrPermission)
}

func TestCleanupReportedMarker_EncodingFailureRetainsRecovery(t *testing.T) {
	mode := evidencecleanup.ModeExecution
	outcome := evidencecleanup.NewOutcome(&mode)
	invalid := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	outcome.CapturedTime = &invalid
	outcome.Error = &evidencecleanup.OutcomeError{Code: evidencecleanup.CodeCoordination,
		Message: "recovery required", Paths: []string{"record"}, RecoverySteps: []string{"stop writers first"}}
	var stdout, stderr strings.Builder
	cause := errors.New("service failed")
	o := &cleanOptions{format: "json", errOut: &stderr}
	err := o.writeOutcome(&stdout, outcome, cause)
	assert.ErrorIs(t, err, cause)
	var encoding *json.MarshalerError
	assert.ErrorAs(t, err, &encoding)
	assert.False(t, CleanupDiagnosticsReported(err))
	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), "stop writers first")
	assert.Contains(t, stderr.String(), `"record"`)
}
