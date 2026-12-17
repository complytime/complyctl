// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"context"
	"crypto/sha256"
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

func TestScanPublication_LargeReportsBindAndExitZero(t *testing.T) {
	root, workspace := setupCoordHost(t)
	listener := coordListener(t)
	cmd, logs := startCoordHost(t, root, workspacecoord.OperationScan,
		coordLargeReportMode, listener.Addr().String())
	for _, stage := range []string{"startup", "generate", "scan", "shutdown"} {
		releaseCoordStage(t, awaitCoordStage(t, listener, stage))
	}
	require.NoError(t, cmd.Wait(), "large scan must exit 0: %s", logs.String())
	assertCoordResolved(t, workspace, false)
	manifest := readScanPublication(t, workspace)
	require.Len(t, manifest.Reports, 2)
	for _, report := range manifest.Reports {
		info, err := os.Stat(filepath.Join(workspace, report.Path))
		require.NoError(t, err)
		assert.Greater(t, info.Size(), int64(reportpublication.MaxBytes))
		assert.LessOrEqual(t, info.Size(), int64(reportpublication.MaxReportBytes))
	}
}

func TestScanPublication_SharedScansOverlapWithoutStartupRestriction(t *testing.T) {
	workspace := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), coordTestTimeout)
	defer cancel()
	workers := []*publicationBarrier{newPublicationBarrier(), newPublicationBarrier()}
	for i, worker := range workers {
		go func() {
			defer close(worker.exited)
			worker.done <- concurrentReportPublication(ctx, workspace, fmt.Sprintf("scan-%d", i), worker)
		}()
	}
	t.Cleanup(func() {
		cancel()
		for _, worker := range workers {
			select {
			case <-worker.exited:
			case <-time.After(coordTestTimeout):
				assert.Fail(t, "concurrent publication did not terminate after cancellation")
			}
		}
	})
	first := awaitPublicationStage(t, ctx, workers[0].atCommit, workers[0].done)
	second := awaitPublicationStage(t, ctx, workers[1].atCommit, workers[1].done)
	require.NotEqual(t, first.manifest.ScanID, second.manifest.ScanID)
	assertPendingActivityIdentity(t, workspace, first)
	assertPendingActivityIdentity(t, workspace, second)
	assertConcurrentActivities(t, workspace, 2)
	assertPublicationCleanupBusy(t, workspace)
	assert.NoDirExists(t, filepath.Join(workspace, reportpublication.Directory), "both nonempty sets wait before commit")

	close(workers[0].allowCommit)
	awaitPublicationStage(t, ctx, workers[0].committed, workers[0].done)
	firstManifest := assertConcurrentManifest(t, workspace, first)
	assertConcurrentActivities(t, workspace, 2)
	assertPublicationCleanupBusy(t, workspace)
	close(workers[0].allowReturn)
	require.NoError(t, awaitPublicationStage(t, ctx, workers[0].done, nil))
	assertConcurrentActivities(t, workspace, 1)
	assertPublicationCleanupBusy(t, workspace)

	close(workers[1].allowCommit)
	awaitPublicationStage(t, ctx, workers[1].committed, workers[1].done)
	secondManifest := assertConcurrentManifest(t, workspace, second)
	assert.Equal(t, firstManifest, assertConcurrentManifest(t, workspace, first),
		"the second publication must not change the first committed report set")
	for _, firstReport := range firstManifest.Reports {
		for _, secondReport := range secondManifest.Reports {
			assert.NotEqual(t, firstReport.Path, secondReport.Path, "publication membership stays isolated")
		}
	}
	entries, err := os.ReadDir(filepath.Join(workspace, reportpublication.Directory))
	require.NoError(t, err)
	assert.Len(t, entries, 2, "both manifests committed without clobbering or mixing members")
	assertConcurrentActivities(t, workspace, 1)
	assertPublicationCleanupBusy(t, workspace)
	close(workers[1].allowReturn)
	require.NoError(t, awaitPublicationStage(t, ctx, workers[1].done, nil))
	assertCoordResolved(t, workspace, false)
	cleanup, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	require.NoError(t, err, "cleanup enters only after both complete protected publication")
	require.NoError(t, cleanup.CheckNoActivity())
	require.NoError(t, cleanup.Close())
}

type pendingPublication struct {
	manifest    reportpublication.Manifest
	writerPaths []string
}

type publicationBarrier struct {
	atCommit    chan pendingPublication
	allowCommit chan struct{}
	committed   chan struct{}
	allowReturn chan struct{}
	done        chan error
	exited      chan struct{}
}

func newPublicationBarrier() *publicationBarrier {
	return &publicationBarrier{atCommit: make(chan pendingPublication, 1), allowCommit: make(chan struct{}),
		committed: make(chan struct{}), allowReturn: make(chan struct{}), done: make(chan error, 1), exited: make(chan struct{})}
}

// Workers return errors through channels; only the test goroutine makes assertions.
func concurrentReportPublication(ctx context.Context, workspace, name string, barrier *publicationBarrier) error {
	return withProviderOperation(workspace, workspacecoord.OperationScan, func(op *providerOperation) error {
		eval := output.NewEvaluator(name, name, "", nil, nil, nil, nil)
		dir := filepath.Join(workspace, ".complytime", "scan")
		logPath, err := eval.Write(dir, complytime.EvalLogFormatJSON)
		if err != nil {
			return err
		}
		markdown := output.NewMarkdown(name, eval.GemaraLog())
		markdown.SetEmbedEvaluationLog(logPath)
		markdownPath, err := markdown.Write(dir)
		if err != nil {
			return err
		}
		recordScanReport([]*scanPublication{op.publication}, logPath)
		recordScanReport([]*scanPublication{op.publication}, markdownPath)
		commit := op.publication.commitManifest
		op.publication.commitManifest = func(manifest reportpublication.Manifest) error {
			select {
			case barrier.atCommit <- pendingPublication{manifest: manifest, writerPaths: []string{logPath, markdownPath}}:
			case <-ctx.Done():
				return ctx.Err()
			}
			if err := waitPublicationRelease(ctx, barrier.allowCommit); err != nil {
				return err
			}
			if err := commit(manifest); err != nil {
				return err
			}
			close(barrier.committed)
			return waitPublicationRelease(ctx, barrier.allowReturn)
		}
		return nil
	})
}

func waitPublicationRelease(ctx context.Context, release <-chan struct{}) error {
	select {
	case <-release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func awaitPublicationStage[T any](t *testing.T, ctx context.Context, stage <-chan T, done <-chan error) T {
	t.Helper()
	select {
	case value := <-stage:
		return value
	case err := <-done:
		require.NoError(t, err)
		require.FailNow(t, "scan returned before the expected publication stage")
	case <-ctx.Done():
		require.NoError(t, ctx.Err(), "publication barrier deadline")
	}
	var zero T
	return zero
}

func assertConcurrentActivities(t *testing.T, workspace string, count int) {
	t.Helper()
	entries, err := os.ReadDir(coordRecords(workspace))
	require.NoError(t, err)
	assert.Len(t, entries, count)
}

func assertPendingActivityIdentity(t *testing.T, workspace string, pending pendingPublication) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(coordRecords(workspace), "operation-"+pending.manifest.ScanID+".json"))
	require.NoError(t, err)
	var activity struct {
		ID        string    `json:"id"`
		StartedAt time.Time `json:"started_at"`
	}
	require.NoError(t, json.Unmarshal(data, &activity))
	assert.Equal(t, activity.ID, pending.manifest.ScanID)
	assert.Equal(t, activity.StartedAt, pending.manifest.StartedAt)
}

func assertPublicationCleanupBusy(t *testing.T, workspace string) {
	t.Helper()
	cleanup, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	if cleanup != nil {
		assert.NoError(t, cleanup.Close())
	}
	assert.ErrorIs(t, err, workspacecoord.ErrBusy)
}

func assertConcurrentManifest(t *testing.T, workspace string, pending pendingPublication) reportpublication.Manifest {
	t.Helper()
	path := filepath.Join(workspace, reportpublication.Directory, pending.manifest.ScanID+".json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	manifest, err := reportpublication.Parse(data)
	require.NoError(t, err)
	assert.Equal(t, pending.manifest.ScanID, manifest.ScanID)
	assert.Equal(t, pending.manifest.StartedAt, manifest.StartedAt)
	require.Len(t, manifest.Reports, 2)
	for i, writerPath := range pending.writerPaths {
		relative, err := filepath.Rel(workspace, writerPath)
		require.NoError(t, err)
		data, err := os.ReadFile(writerPath)
		require.NoError(t, err)
		sum := sha256.Sum256(data)
		format := reportpublication.FormatJSON
		if i == 1 {
			format = reportpublication.FormatMarkdown
		}
		assert.Equal(t, reportpublication.Report{Path: relative, Format: format, SHA256: fmt.Sprintf("%x", sum)}, manifest.Reports[i])
	}
	return *manifest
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
				eval := output.NewLegacyEvaluator("policy", "target", "", nil, nil, nil, nil)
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
