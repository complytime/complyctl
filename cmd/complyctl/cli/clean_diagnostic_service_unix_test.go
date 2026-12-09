// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func TestCleanDetails_ActualPreflightAndIndependentSameScopeError(t *testing.T) {
	workspace := t.TempDir()
	requireCleanSupport(t, workspace)
	unit := addCleanEvaluation(t, workspace, "blocked", cleanTestStart)
	addCleanReport(t, workspace, unit)
	require.NoError(t, os.Symlink("missing-target", filepath.Join(workspace, unit, "unsafe")))
	before := snapshotCleanWorkspace(t, workspace)
	result, serviceErr := evidencecleanup.Preview(evidencecleanup.PreviewOptions{
		Workspace: workspace, OlderThan: "30d", Clock: cleanClock(time.Now)})
	require.ErrorIs(t, serviceErr, evidencecleanup.ErrPreflightBlocked)
	require.NotNil(t, result)
	independent := &os.PathError{Op: "close", Path: unit, Err: errors.New("independent descriptor release failed")}
	combined := errors.Join(serviceErr, independent)
	outcome := evidencecleanup.PreviewOutcome(result, combined)
	require.Equal(t, evidencecleanup.CodeSafety, outcome.Groups[0].Reasons[0].Code)
	details := outcome.Error.Details()
	require.Len(t, details, 2)
	assert.Equal(t, evidencecleanup.CodeSafety, details[1].Code)
	assert.Equal(t, []string{unit}, details[1].Paths)
	for _, verbose := range []bool{false, true} {
		text := cleanOutcomeText(outcome, verbose)
		assert.Equal(t, 1, strings.Count(text, "symlink or special file"), text)
		assert.Equal(t, 1, strings.Count(text, "independent descriptor release failed"), text)
		assert.Equal(t, 1, strings.Count(text, strconv.Quote(unit)), text)
	}
	assert.ErrorIs(t, combined, independent)
	assertCleanWorkspaceUnchanged(t, workspace, before)
}
