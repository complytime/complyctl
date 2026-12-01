// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

// Use actual small managed reports, all referencing a missing contained file
// in one recognized evaluation. No synthetic Result or nil service error hides
// the top-level failure graph, and the files stay below inventory limits.
func blockedServiceFixture(t testing.TB, count int) (string, []string) {
	t.Helper()
	workspace := t.TempDir()
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	require.NoError(t, err)
	require.NoError(t, access.CheckCleanupSupport())
	require.NoError(t, access.Close())
	unit := filepath.Join(managedDirectory, "ampel", resultsDirectory, "policy", "target", fixtureUnit)
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, unit), 0o700))
	dir := filepath.Join(workspace, reportDirectory)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	original, err := fixtureEvaluator("policy", "target", filepath.Join(unit, "missing.json")).Write(dir, "json")
	require.NoError(t, err)
	data, err := os.ReadFile(original)
	require.NoError(t, err)
	require.Less(t, len(data), 4096)
	require.NoError(t, os.Remove(original))
	root, err := os.OpenRoot(workspace)
	require.NoError(t, err)
	defer func() { require.NoError(t, root.Close()) }()
	paths := make([]string, count)
	for index := range count {
		paths[index] = filepath.Join(reportDirectory, fmt.Sprintf("evaluation-log-%05d.json", index))
		require.NoError(t, root.WriteFile(paths[index], data, 0o600))
	}
	return workspace, paths
}

func blockedServiceOutcome(workspace string, execution bool) (Outcome, error) {
	build, err := blockedServiceCall(workspace, execution)
	return build(), err
}

func blockedServiceCall(workspace string, execution bool) (func() Outcome, error) {
	clock := &previewClock{now: time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)}
	if execution {
		result, err := Run(Options{Workspace: workspace, OlderThan: "30d", Clock: clock})
		return func() Outcome { return ExecutionOutcome(result, err) }, err
	}
	result, err := Preview(PreviewOptions{Workspace: workspace, OlderThan: "30d", Clock: clock})
	return func() Outcome { return PreviewOutcome(result, err) }, err
}

func TestOutcome_ActualBlockedServiceScaling(t *testing.T) {
	// Require the small case to be shallow before creating the 10k fixture.
	// This prevents a regression from running a known quadratic large repro.
	for _, count := range []int{64, 10000} {
		workspace, paths := blockedServiceFixture(t, count)
		before := groupSnapshot(t, workspace)
		for _, execution := range []bool{false, true} {
			build, serviceErr := blockedServiceCall(workspace, execution)
			require.ErrorIs(t, serviceErr, ErrPreflightBlocked)
			require.LessOrEqual(t, rawErrorDepth(serviceErr), 8)
			var start, end runtime.MemStats
			runtime.ReadMemStats(&start)
			outcome := build()
			require.NotNil(t, outcome.Error)
			require.Len(t, outcome.Error.Causes, count)
			assert.Equal(t, paths, outcome.Error.Paths)
			for index, cause := range outcome.Error.Causes {
				assert.Equal(t, []string{paths[index]}, cause.Paths)
				assert.Contains(t, cause.Message, paths[index])
				require.Len(t, cause.Causes, 1)
				assert.Empty(t, cause.Causes[0].Causes)
			}
			assert.Equal(t, []string{}, outcome.RemovedPaths)
			assert.Equal(t, count, *outcome.Totals.Reports.Kept)
			assert.Equal(t, 1, *outcome.Totals.Evaluations.Kept)
			data, err := json.Marshal(outcome)
			require.NoError(t, err)
			runtime.ReadMemStats(&end)
			allocated := end.TotalAlloc - start.TotalAlloc
			assert.Less(t, float64(allocated), float64(count)*32768,
				"error-bearing envelope construction and encoding must stay linear")
			assert.Less(t, len(data), count*5000)
			t.Logf("reports=%d execution=%t JSON=%d allocated=%d raw-depth=%d causes=%d", count, execution,
				len(data), allocated, rawErrorDepth(serviceErr), len(outcome.Error.Causes))
		}
		assert.Equal(t, before, groupSnapshot(t, workspace))
	}
}

func rawErrorDepth(err error) int {
	if err == nil {
		return 0
	}
	depth := 0
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			depth = max(depth, rawErrorDepth(child))
		}
	} else {
		depth = rawErrorDepth(errors.Unwrap(err))
	}
	return depth + 1
}

func BenchmarkOutcome_ActualBlockedService(b *testing.B) {
	for _, count := range []int{100, 1000, 10000} {
		for _, execution := range []bool{false, true} {
			b.Run(fmt.Sprintf("reports=%d/execution=%t", count, execution), func(b *testing.B) {
				workspace, _ := blockedServiceFixture(b, count)
				b.ReportAllocs()
				var wireBytes int
				for b.Loop() {
					outcome, err := blockedServiceOutcome(workspace, execution)
					require.ErrorIs(b, err, ErrPreflightBlocked)
					data, err := json.Marshal(outcome)
					require.NoError(b, err)
					wireBytes = len(data)
					runtime.KeepAlive(data)
				}
				b.ReportMetric(float64(wireBytes), "JSON-B/op")
			})
		}
	}
}

func BenchmarkOutcome_ActualServiceErrorEncoding(b *testing.B) {
	for _, count := range []int{100, 1000, 10000} {
		for _, execution := range []bool{false, true} {
			b.Run(fmt.Sprintf("reports=%d/execution=%t", count, execution), func(b *testing.B) {
				workspace, _ := blockedServiceFixture(b, count)
				build, err := blockedServiceCall(workspace, execution)
				require.ErrorIs(b, err, ErrPreflightBlocked)
				b.ReportAllocs()
				for b.Loop() {
					data, err := json.Marshal(build())
					require.NoError(b, err)
					runtime.KeepAlive(data)
				}
			})
		}
	}
}
