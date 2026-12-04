// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

func TestCleanOutput_InvalidUTF8Files(t *testing.T) {
	workspace := t.TempDir()
	requireCleanSupport(t, workspace)
	unit := addCleanEvaluation(t, workspace, "bytes", cleanTestStart)
	for _, name := range []string{"proof~\xfe", "proof~\xff"} {
		require.NoError(t, os.WriteFile(filepath.Join(workspace, unit, name), []byte("proof"), 0o600))
	}
	out, _, err := executeCleanStreams(t, "--workspace", workspace, "--older-than", "1m", "--format=json")
	require.NoError(t, err)
	decodeCleanOutcome(t, out)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(out), &fields))
	var metadata map[string]string
	require.NoError(t, json.Unmarshal(fields["path_bytes"], &metadata))
	want := map[string]string{}
	for _, prefix := range []string{"/removed_paths", "/groups/0/removed_paths",
		"/groups/0/members/0/removed_paths"} {
		want[prefix+"/1"] = base64.StdEncoding.EncodeToString([]byte(filepath.Join(unit, "proof~\xfe")))
		want[prefix+"/2"] = base64.StdEncoding.EncodeToString([]byte(filepath.Join(unit, "proof~\xff")))
	}
	assert.Equal(t, want, metadata)
	var removed []string
	require.NoError(t, json.Unmarshal(fields["removed_paths"], &removed))
	assert.Equal(t, []string{filepath.Join(unit, "proof.json"), filepath.Join(unit, "proof~\ufffd"),
		filepath.Join(unit, "proof~\ufffd"), unit}, removed)
	assert.NoDirExists(t, filepath.Join(workspace, unit))
}

func TestCleanOutput_LateWorkspacePathBytes(t *testing.T) {
	for _, preview := range []bool{false, true} {
		t.Run(strconv.FormatBool(preview), func(t *testing.T) {
			workspace := filepath.Join(t.TempDir(), "busy~\xff")
			require.NoError(t, os.Mkdir(workspace, 0o700))
			requireCleanSupport(t, workspace)
			access, err := workspacecoord.Acquire(workspacecoord.Options{
				Workspace: workspace, Mode: workspacecoord.Shared})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, access.Close()) })
			out, _, err := executeCleanStreams(t, "--workspace", workspace, "--older-than", "1m",
				"--format=json", "--dry-run="+strconv.FormatBool(preview))
			require.Error(t, err)
			result := decodeCleanOutcome(t, out)
			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(out), &fields))
			var metadata map[string]string
			require.NoError(t, json.Unmarshal(fields["path_bytes"], &metadata))
			original, err := base64.StdEncoding.Strict().DecodeString(metadata["/workspace"])
			require.NoError(t, err)
			assert.Equal(t, []byte(workspace), original, "CLI fallback must precede metadata refresh")
			assert.Nil(t, result.Groups)
			assert.Nil(t, result.Totals)
			assert.Equal(t, []string{}, result.RemovedPaths)
		})
	}
}

func TestCleanOutput_EarlyErrorPathBytes(t *testing.T) {
	path := "unknown/\xff"
	failure := &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	var stdout bytes.Buffer
	options := &cleanOptions{format: "json"}
	require.ErrorIs(t, options.writeEarly(&stdout, failure, evidencecleanup.CodeWorkspace), failure)
	result := decodeCleanOutcome(t, stdout.String())
	assert.Nil(t, result.Workspace)
	assert.Nil(t, result.Groups)
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte(path)), result.PathBytes["/error/paths/0"])
	assert.Equal(t, map[string]string{"/error/paths/0": base64.StdEncoding.EncodeToString([]byte(path))},
		result.PathBytes)
	// Ordinary text retains byte escapes rather than interpreting JSON's display
	// replacement as the removed filesystem path, including output-error fallback.
	outcome := evidencecleanup.ExecutionOutcome(&evidencecleanup.Result{Groups: []evidencecleanup.GroupExecution{{
		RemovedPaths: []string{path}, Members: []evidencecleanup.MemberResult{{Path: path,
			Kind: evidencecleanup.MemberEvaluation, RemovedPaths: []string{path}}},
	}}}, nil)
	assert.Contains(t, cleanOutcomeText(outcome, true), `unknown/\xff`)
	var diagnostics bytes.Buffer
	options.errOut = &diagnostics
	writeErr := errors.New("stdout failed")
	require.ErrorIs(t, options.writeOutcome(&cleanFailureWriter{err: writeErr}, outcome, failure), writeErr)
	assert.Contains(t, diagnostics.String(), `Actually removed: "unknown/\xff"`)
}
