// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func TestCleanOutput_ActualBlockedServicePipeline(t *testing.T) {
	const count = 256
	workspace := t.TempDir()
	requireCleanSupport(t, workspace)
	unit := addCleanEvaluation(t, workspace, "shared", cleanTestStart)
	original := addCleanReport(t, workspace, unit)
	data, err := os.ReadFile(filepath.Join(workspace, original))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(workspace, original)))
	// Valid managed reports retain a shared evaluation when their referenced
	// contained evidence disappears. Exercise the real command and service,
	// not an injected Result or nil error that bypasses top-level diagnostics.
	require.NoError(t, os.Remove(filepath.Join(workspace, unit, "proof.json")))
	root, err := os.OpenRoot(workspace)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, root.Close()) })
	paths := make([]string, count)
	for index := range count {
		paths[index] = filepath.Join(".complytime", "scan", fmt.Sprintf("evaluation-log-%05d.json", index))
		require.NoError(t, root.WriteFile(paths[index], data, 0o600))
	}
	before := snapshotCleanWorkspace(t, workspace)
	for _, preview := range []bool{false, true} {
		for _, format := range []string{"text", "json"} {
			for _, verbose := range []bool{false, true} {
				t.Run(fmt.Sprintf("preview=%t/%s/verbose=%t", preview, format, verbose), func(t *testing.T) {
					out, _, err := executeCleanStreams(t, "--workspace", workspace, "--older-than", "30d",
						"--dry-run="+strconv.FormatBool(preview), "--format="+format,
						"--verbose="+strconv.FormatBool(verbose))
					require.ErrorIs(t, err, evidencecleanup.ErrPreflightBlocked)
					assert.Less(t, len(out), count*8000)
					if format == "json" {
						outcome := decodeCleanOutcome(t, out)
						require.NotNil(t, outcome.Error)
						assert.Equal(t, paths, outcome.Error.Paths)
						require.Len(t, outcome.Error.Causes, count)
						for index, cause := range outcome.Error.Causes {
							assert.Equal(t, []string{paths[index]}, cause.Paths)
							assert.Contains(t, cause.Message, "member "+strconv.Quote(paths[index]))
						}
						assert.Equal(t, count, *outcome.Totals.Reports.Kept)
						assert.Equal(t, 1, *outcome.Totals.Evaluations.Kept)
						assert.Equal(t, []string{}, outcome.RemovedPaths)
						assert.Equal(t, map[string]string{}, outcome.PathBytes)
					} else {
						for _, path := range paths {
							assert.Equal(t, 1, strings.Count(out, strconv.Quote(path)), "each affected report has one path listing")
						}
						assert.NotContains(t, out, "Nothing to clean")
						assert.Equal(t, 1, strings.Count(out, "open contained evidence"), "distinct shared cause appears once")
					}
					assertCleanWorkspaceUnchanged(t, workspace, before)
				})
			}
		}
	}
}
