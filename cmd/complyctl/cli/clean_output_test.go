// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/log"
)

func executeCleanStreams(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	saveLogger(t)
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	cmd := New()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(append([]string{"clean"}, args...))
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func decodeCleanOutcome(t *testing.T, stdout string) evidencecleanup.Outcome {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var result evidencecleanup.Outcome
	require.NoError(t, decoder.Decode(&result), stdout)
	var extra any
	require.ErrorIs(t, decoder.Decode(&extra), io.EOF, "stdout must contain one document")
	assert.True(t, strings.HasSuffix(stdout, "\n"))
	assert.Equal(t, 1, result.SchemaVersion)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(stdout), &fields))
	assert.ElementsMatch(t, []string{"schema_version", "mode", "workspace", "captured_time",
		"cutoff", "totals", "groups", "exclusions", "removed_paths", "error", "path_bytes"}, mapCleanKeys(fields))
	var metadata map[string]string
	require.NoError(t, json.Unmarshal(fields["path_bytes"], &metadata))
	require.NotNil(t, metadata, "path_bytes must be an object, not null")
	assertCleanNestedWire(t, fields)
	return result
}

// Keep the wire oracle independent of production JSON tags: decoding back into
// Outcome alone lets an encoder and decoder drift together unnoticed.
func assertCleanNestedWire(t *testing.T, fields map[string]json.RawMessage) {
	t.Helper()
	if string(fields["totals"]) != "null" {
		totals := cleanWireObject(t, fields["totals"], "reports", "evaluations")
		for _, kind := range []string{"reports", "evaluations"} {
			cleanWireObject(t, totals[kind], "deleted", "kept", "would_delete", "partial", "failed")
		}
	}
	for _, raw := range cleanWireArray(t, fields["groups"], true) {
		group := cleanWireObject(t, raw, "id", "status", "reasons", "members", "removed_paths", "error")
		assertCleanWireReasons(t, group["reasons"])
		cleanWireArray(t, group["removed_paths"], false)
		assertCleanWireError(t, group["error"])
		for _, rawMember := range cleanWireArray(t, group["members"], false) {
			member := cleanWireObject(t, rawMember, "path", "kind", "status", "reasons", "removed_paths", "error")
			assertCleanWireReasons(t, member["reasons"])
			cleanWireArray(t, member["removed_paths"], false)
			assertCleanWireError(t, member["error"])
		}
	}
	for _, raw := range cleanWireArray(t, fields["exclusions"], true) {
		exclusion := cleanWireObject(t, raw, "path", "status", "reasons")
		assertCleanWireReasons(t, exclusion["reasons"])
	}
	cleanWireArray(t, fields["removed_paths"], false)
	assertCleanWireError(t, fields["error"])
}

func cleanWireObject(t *testing.T, raw json.RawMessage, keys ...string) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.NotNil(t, fields)
	assert.ElementsMatch(t, keys, mapCleanKeys(fields), string(raw))
	return fields
}

func cleanWireArray(t *testing.T, raw json.RawMessage, nullable bool) []json.RawMessage {
	t.Helper()
	var values []json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &values))
	if !nullable {
		require.NotNil(t, values, "known arrays must not be null: %s", raw)
	}
	return values
}

func assertCleanWireReasons(t *testing.T, raw json.RawMessage) {
	t.Helper()
	for _, value := range cleanWireArray(t, raw, false) {
		reason := cleanWireObject(t, value, "code", "message", "paths")
		cleanWireArray(t, reason["paths"], false)
	}
}

func assertCleanWireError(t *testing.T, raw json.RawMessage) {
	t.Helper()
	if string(raw) == "null" {
		return
	}
	detail := cleanWireObject(t, raw, "code", "message", "paths", "recovery_steps", "causes")
	cleanWireArray(t, detail["paths"], false)
	cleanWireArray(t, detail["recovery_steps"], false)
	for _, cause := range cleanWireArray(t, detail["causes"], false) {
		assertCleanWireError(t, cause)
	}
}

func TestCleanOutput_IndependentNestedWireValues(t *testing.T) {
	zero, one := 0, 1
	reason := evidencecleanup.Reason{Code: evidencecleanup.CodeRemoval,
		Message: "unlink failed", Paths: []string{"evaluation/remaining"}}
	detail := &evidencecleanup.OutcomeError{Code: evidencecleanup.CodeRemoval,
		Message: "unlink failed", Paths: reason.Paths, RecoverySteps: []string{"inspect remaining"},
		Causes: []*evidencecleanup.OutcomeError{{Code: evidencecleanup.CodeAccess,
			Message: "denied", Paths: []string{}, RecoverySteps: []string{},
			Causes: []*evidencecleanup.OutcomeError{}}}}
	outcome := evidencecleanup.NewOutcome(nil)
	outcome.Totals = &evidencecleanup.OutcomeTotals{
		Reports: evidencecleanup.MemberTotals{Deleted: &zero, Kept: &one,
			WouldDelete: &zero, Partial: &zero, Failed: &zero},
		Evaluations: evidencecleanup.MemberTotals{Deleted: &zero, Kept: &zero,
			WouldDelete: &zero, Partial: &one, Failed: &one}}
	outcome.Groups = []evidencecleanup.OutcomeGroup{{ID: "evaluation", Status: evidencecleanup.OutcomePartial,
		Reasons: []evidencecleanup.Reason{reason}, RemovedPaths: []string{"evaluation/removed"}, Error: detail,
		Members: []evidencecleanup.OutcomeMember{
			{Path: "evaluation", Kind: evidencecleanup.MemberEvaluation, Status: evidencecleanup.OutcomePartial,
				Reasons: []evidencecleanup.Reason{reason}, RemovedPaths: []string{"evaluation/removed"}, Error: detail},
			{Path: "report", Kind: evidencecleanup.MemberReport, Status: evidencecleanup.OutcomeKept,
				Reasons: []evidencecleanup.Reason{}, RemovedPaths: []string{}},
		}}}
	outcome.Exclusions = []evidencecleanup.OutcomeExclusion{{Path: "legacy", Status: evidencecleanup.OutcomeExcluded,
		Reasons: []evidencecleanup.Reason{{Code: evidencecleanup.CodeExcluded, Message: "unmanaged", Paths: []string{"legacy"}}}}}
	outcome.RemovedPaths, outcome.Error = []string{"evaluation/removed"}, detail
	var stdout bytes.Buffer
	options := &cleanOptions{format: complytime.OutputFormatJSON}
	require.NoError(t, options.writeOutcome(&stdout, outcome, nil))
	// Literal JSON is the consumer contract, not a round-trip through service types.
	const reasonJSON = `{"code":"removal_failure","message":"unlink failed","paths":["evaluation/remaining"]}`
	const errorJSON = `{"code":"removal_failure","message":"unlink failed","paths":["evaluation/remaining"],
		"recovery_steps":["inspect remaining"],"causes":[{"code":"access_failure","message":"denied",
		"paths":[],"recovery_steps":[],"causes":[]}]}`
	expected := `{"schema_version":1,"mode":null,"workspace":null,"captured_time":null,"cutoff":null,
		"totals":{"reports":{"deleted":0,"kept":1,"would_delete":0,"partial":0,"failed":0},
		"evaluations":{"deleted":0,"kept":0,"would_delete":0,"partial":1,"failed":1}},
		"groups":[{"id":"evaluation","status":"partial","reasons":[` + reasonJSON + `],
		"members":[{"path":"evaluation","kind":"evaluation","status":"partial","reasons":[` + reasonJSON + `],
		"removed_paths":["evaluation/removed"],"error":` + errorJSON + `},
		{"path":"report","kind":"report","status":"kept","reasons":[],"removed_paths":[],"error":null}],
		"removed_paths":["evaluation/removed"],"error":` + errorJSON + `}],
		"exclusions":[{"path":"legacy","status":"excluded","reasons":[{"code":"outside_managed_scope",
		"message":"unmanaged","paths":["legacy"]}]}],"removed_paths":["evaluation/removed"],"error":` + errorJSON + `,"path_bytes":{}}`
	assert.JSONEq(t, expected, stdout.String())
	decodeCleanOutcome(t, stdout.String())
	unknownCounts, err := json.Marshal(evidencecleanup.MemberTotals{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"deleted":null,"kept":null,"would_delete":null,"partial":null,"failed":null}`,
		string(unknownCounts))
}

func mapCleanKeys(fields map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	return keys
}

func TestCleanOutput_EarlyValidationJSON(t *testing.T) {
	cases := [][]string{
		nil, {"extra"}, {"--older-than", "0d"}, {"--older-than", "1.5h"},
		{"--unknown"}, {"--dry-run=invalid"}, {"--verbose=invalid"},
		{"--older-than"}, {"--workspace"}, {"-z"},
	}
	for _, args := range cases {
		for _, format := range [][]string{{"--format=json"}, {"--format", "json"}} {
			for _, first := range []bool{false, true} {
				tokens := append(append([]string{}, args...), format...)
				if first {
					tokens = append(append([]string{}, format...), args...)
				}
				t.Run(strings.Join(tokens, "_"), func(t *testing.T) {
					saveLogger(t)
					workspace := t.TempDir()
					before := snapshotCleanWorkspace(t, workspace)
					common := &Common{Workspace: workspace}
					calls, hooks := 0, 0
					o := &cleanOptions{Common: common, runCleanup: func(evidencecleanup.Options) (*evidencecleanup.Result, error) {
						calls++
						return nil, errors.New("must not enter service")
					}}
					cmd := cleanCmdWithOptions(o)
					cmd.SilenceErrors, cmd.SilenceUsage = true, true
					cmd.PersistentPreRun = func(_ *cobra.Command, _ []string) { hooks++ }
					var out, diagnostics bytes.Buffer
					cmd.SetOut(&out)
					cmd.SetErr(&diagnostics)
					cmd.SetArgs(tokens)
					lw = &lazyLogWriter{baseDir: workspace}
					logger = log.NewLogger(lw)
					require.Error(t, cmd.Execute())
					result := decodeCleanOutcome(t, out.String())
					assert.Nil(t, result.Workspace)
					assert.Nil(t, result.CapturedTime)
					assert.Nil(t, result.Cutoff)
					assert.Nil(t, result.Totals)
					assert.Nil(t, result.Groups)
					assert.Nil(t, result.Exclusions)
					assert.Equal(t, []string{}, result.RemovedPaths)
					assert.Equal(t, map[string]string{}, result.PathBytes)
					require.NotNil(t, result.Error)
					assert.Equal(t, evidencecleanup.CodeValidation, result.Error.Code)
					if strings.Contains(strings.Join(args, " "), "--dry-run=invalid") {
						assert.Nil(t, result.Mode)
					} else {
						require.NotNil(t, result.Mode)
						assert.Equal(t, evidencecleanup.ModeExecution, *result.Mode)
					}
					assert.Zero(t, calls)
					assert.Zero(t, hooks)
					assert.Nil(t, lw.file)
					assert.NotContains(t, diagnostics.String(), "Debug log:")
					assertCleanWorkspaceUnchanged(t, workspace, before)
				})
			}
		}
	}
}

func TestCleanOutput_ErrorIntentBoundaries(t *testing.T) {
	for _, test := range []struct {
		args []string
		json bool
		mode string
	}{
		{[]string{"--format=json", "--format=text"}, false, ""},
		{[]string{"--format=text", "--format=json", "--dry-run"}, true, "preview"},
		{[]string{"--unknown", "--format", "json"}, true, "execution"},
		{[]string{"extra", "--format=json"}, true, "execution"},
		{[]string{"--format=json", "--format"}, false, ""},
		{[]string{"--format=json", "--format="}, false, ""},
		{[]string{"--format=json", "--format", "--verbose"}, false, ""},
		{[]string{"--format=json", "--format=yaml"}, false, ""},
		{[]string{"--", "--format=json"}, false, ""},
		{[]string{"--format=json", "--", "--format=text"}, true, "execution"},
		{[]string{"--dry-run=invalid", "--format=json"}, true, ""},
		{[]string{"--dry-run", "--dry-run=false", "--format=json"}, true, "execution"},
		{[]string{"--format", "json", "--format", "text"}, false, ""},
		{[]string{"--format=json", "--format", "--format=json"}, true, "execution"},
		{[]string{"--dry-run=invalid", "--format=json", "--", "--dry-run"}, true, ""},
		{[]string{"--dry-run=invalid", "--dry-run=true", "--format=json"}, true, ""},
	} {
		t.Run(strings.Join(test.args, "_"), func(t *testing.T) {
			out, _, err := executeCleanStreams(t, test.args...)
			require.Error(t, err)
			if !test.json {
				assert.Empty(t, out)
				return
			}
			result := decodeCleanOutcome(t, out)
			if test.mode == "" {
				assert.Nil(t, result.Mode)
			} else {
				require.NotNil(t, result.Mode)
				assert.Equal(t, test.mode, *result.Mode)
			}
		})
	}
}

func TestCleanOutput_JSONPreviewAndExecution(t *testing.T) {
	for _, verbose := range []bool{false, true} {
		for _, debug := range []bool{false, true} {
			t.Run(fmtCleanHookCase(debug, verbose), func(t *testing.T) {
				workspace := t.TempDir()
				requireCleanSupport(t, workspace)
				unit := addCleanEvaluation(t, workspace, "old", cleanTestStart)
				report := addCleanReport(t, workspace, unit)
				legacy := filepath.Join(".complytime", "ampel", "results", "legacy.json")
				require.NoError(t, os.WriteFile(filepath.Join(workspace, legacy), []byte("excluded"), 0o600))
				args := []string{"--workspace", workspace, "--older-than", "60m", "--format=json"}
				if verbose {
					args = append(args, "--verbose")
				}
				if debug {
					args = append(args, "--debug")
				}
				before := snapshotCleanWorkspace(t, workspace)
				out, diagnostics, err := executeCleanStreams(t, append(args, "--dry-run")...)
				require.NoError(t, err)
				preview := decodeCleanOutcome(t, out)
				assert.Equal(t, "preview", *preview.Mode)
				assert.Equal(t, workspace, *preview.Workspace)
				assert.Equal(t, time.Hour, preview.CapturedTime.Sub(*preview.Cutoff))
				assert.Equal(t, []string{}, preview.RemovedPaths)
				assert.Equal(t, map[string]string{}, preview.PathBytes)
				assert.Equal(t, 1, *preview.Totals.Reports.WouldDelete)
				assert.Equal(t, 1, *preview.Totals.Evaluations.WouldDelete)
				assert.Zero(t, *preview.Totals.Evaluations.Deleted)
				require.Len(t, preview.Groups, 1)
				assert.Equal(t, evidencecleanup.OutcomeWouldDelete, preview.Groups[0].Status)
				assert.Equal(t, []string{unit, report}, []string{preview.Groups[0].Members[0].Path, preview.Groups[0].Members[1].Path})
				require.Len(t, preview.Exclusions, 1)
				assert.Equal(t, legacy, preview.Exclusions[0].Path)
				assert.Equal(t, evidencecleanup.OutcomeExcluded, preview.Exclusions[0].Status)
				assert.Equal(t, evidencecleanup.CodeExcluded, preview.Exclusions[0].Reasons[0].Code)
				assert.Nil(t, preview.Error)
				assert.NotContains(t, diagnostics, "Debug log:")
				assertCleanWorkspaceUnchanged(t, workspace, before)
				out, _, err = executeCleanStreams(t, args...)
				require.NoError(t, err)
				execution := decodeCleanOutcome(t, out)
				assert.Equal(t, map[string]string{}, execution.PathBytes)
				assert.Equal(t, "execution", *execution.Mode)
				assert.Equal(t, 1, *execution.Totals.Reports.Deleted)
				assert.Equal(t, 1, *execution.Totals.Evaluations.Deleted)
				assert.Equal(t, []string{filepath.Join(unit, "proof.json"), unit, report}, execution.RemovedPaths)
				assert.Equal(t, execution.RemovedPaths, execution.Groups[0].RemovedPaths)
				assert.NoDirExists(t, filepath.Join(workspace, unit))
				assert.NoFileExists(t, filepath.Join(workspace, report))
			})
		}
	}
}

func TestCleanOutput_DefaultAgeAndVerboseReadOnly(t *testing.T) {
	for _, extra := range [][]string{nil, {"--verbose"}, {"--debug"}, {"--verbose", "--debug"}} {
		t.Run(strings.Join(extra, "_"), func(t *testing.T) {
			workspace := t.TempDir()
			requireCleanSupport(t, workspace)
			unit := addCleanEvaluation(t, workspace, "newer", time.Now().UTC().Format("20060102T150405Z"))
			report := addCleanReport(t, workspace, unit)
			before := snapshotCleanWorkspace(t, workspace)
			args := append([]string{"--workspace", workspace, "--older-than", "30d", "--dry-run"}, extra...)
			out, _, err := executeCleanStreams(t, args...)
			require.NoError(t, err)
			assert.Contains(t, out, "Retained (includes blocked): 1 report file and 1 evaluation directory.")
			assert.Contains(t, out, "newer than the 30-day cutoff")
			assert.NotContains(t, out, "Blocker")
			assert.NotContains(t, out, "irreversibly")
			if strings.Contains(strings.Join(extra, " "), "--verbose") {
				assert.Contains(t, out, unit)
				assert.Contains(t, out, report)
				assert.Contains(t, out, "Cutoff (UTC, exclusive):")
			} else {
				assert.NotContains(t, out, unit)
				assert.NotContains(t, out, report)
				assert.NotContains(t, out, "Cutoff (UTC, exclusive):")
			}
			assertCleanWorkspaceUnchanged(t, workspace, before)
		})
	}
}

type cleanShortWriter struct{ calls int }

func (w *cleanShortWriter) Write(data []byte) (int, error) { w.calls++; return len(data) / 2, nil }

func TestCleanOutput_WriteFailurePreservesCausesAndProgress(t *testing.T) {
	for _, format := range []string{complytime.OutputFormatHuman, complytime.OutputFormatText, complytime.OutputFormatJSON} {
		for _, serviceFails := range []bool{false, true} {
			t.Run(format+map[bool]string{true: "-partial", false: "-success"}[serviceFails], func(t *testing.T) {
				workspace := t.TempDir()
				serviceErr := &os.PathError{Op: "unlink", Path: "evaluation/remaining", Err: os.ErrPermission}
				calls := 0
				var diagnostics bytes.Buffer
				o := &cleanOptions{Common: &Common{Workspace: workspace}, olderThan: "1m", format: format,
					errOut: &diagnostics, runCleanup: func(evidencecleanup.Options) (*evidencecleanup.Result, error) {
						calls++
						result := &evidencecleanup.Result{Workspace: workspace, Groups: []evidencecleanup.GroupExecution{{
							Deleted: !serviceFails, PartialLoss: serviceFails, RemovedPaths: []string{"evaluation/removed"},
							Members: []evidencecleanup.MemberResult{{Path: "evaluation", Kind: evidencecleanup.MemberEvaluation,
								Status: evidencecleanup.ExecutionDeleted, RemovedPaths: []string{"evaluation/removed"}}},
						}}}
						if serviceFails {
							result.Groups[0].Failure = serviceErr.Error()
							result.Groups[0].Members[0].Status = evidencecleanup.ExecutionPartial
							result.Groups[0].Members[0].Failure = serviceErr.Error()
							return result, serviceErr
						}
						return result, nil
					}}
				writer := &cleanShortWriter{}
				err := o.run(writer)
				require.ErrorIs(t, err, io.ErrShortWrite)
				assert.Equal(t, 1, writer.calls, "do not attempt a replacement JSON document")
				assert.Equal(t, 1, calls, "never retry deletion")
				assert.Contains(t, diagnostics.String(), `removed "evaluation/removed"`)
				if serviceFails {
					assert.ErrorIs(t, err, os.ErrPermission)
					var pathError *os.PathError
					require.ErrorAs(t, err, &pathError)
					assert.Same(t, serviceErr, pathError)
					assert.Contains(t, diagnostics.String(), "Partial deletion")
					assert.Contains(t, diagnostics.String(), "no rollback")
				}
			})
		}
	}
}

func TestCleanOutput_FailureEnvelopes(t *testing.T) {
	for _, preview := range []bool{false, true} {
		for _, failure := range []string{"discovery", "safety", "coordination"} {
			t.Run(fmtCleanHookCase(preview, false)+failure, func(t *testing.T) {
				workspace := t.TempDir()
				requireCleanSupport(t, workspace)
				unit := addCleanEvaluation(t, workspace, "newer", time.Now().UTC().Format("20060102T150405Z"))
				report := addCleanReport(t, workspace, unit)
				code := evidencecleanup.CodeSafety
				switch failure {
				case "discovery":
					require.NoError(t, os.WriteFile(filepath.Join(workspace, report), []byte("{"), 0o600))
					code = evidencecleanup.CodeDiscovery
				case "safety":
					require.NoError(t, os.Symlink("proof.json", filepath.Join(workspace, unit, "unsafe")))
				case "coordination":
					operations := filepath.Join(workspace, ".complytime", "coordination", "operations")
					require.NoError(t, os.MkdirAll(operations, 0o700))
					require.NoError(t, os.WriteFile(filepath.Join(operations, "interrupted.json"), []byte("{"), 0o600))
					code = evidencecleanup.CodeCoordination
				}
				before := snapshotCleanWorkspace(t, workspace)
				args := []string{"--workspace", workspace, "--older-than", "30d", "--format=json", "--debug"}
				if preview {
					args = append(args, "--dry-run")
				}
				out, diagnostics, err := executeCleanStreams(t, args...)
				require.Error(t, err)
				outcome := decodeCleanOutcome(t, out)
				require.NotNil(t, outcome.Error)
				assert.Equal(t, code, outcome.Error.Code)
				assert.Equal(t, []string{}, outcome.RemovedPaths)
				assert.NotContains(t, diagnostics, "Debug log:")
				if failure == "safety" {
					require.NotNil(t, outcome.Totals)
					assert.Equal(t, 1, *outcome.Totals.Reports.Kept)
					text := cleanOutcomeText(outcome, false)
					assert.Contains(t, text, "newer than the 30-day cutoff")
					assert.Contains(t, text, unit)
					assert.Contains(t, text, evidencecleanup.CodeSafety)
					assert.NotContains(t, text, "Nothing to clean")
				} else {
					assert.Nil(t, outcome.Totals)
				}
				if failure == "discovery" {
					require.NotEmpty(t, outcome.Groups)
					assert.Equal(t, []string{report}, outcome.Error.Paths)
				}
				if failure == "coordination" {
					assert.Nil(t, outcome.Groups)
					assert.NotEmpty(t, outcome.Error.RecoverySteps)
				}
				assertCleanWorkspaceUnchanged(t, workspace, before)
			})
		}
	}
}

type cleanFailureWriter struct {
	err   error
	calls int
}

func (w *cleanFailureWriter) Write([]byte) (int, error) { w.calls++; return 0, w.err }

func TestCleanOutput_WriteFailureBeforeRemovalRetainsRecovery(t *testing.T) {
	for _, format := range []string{complytime.OutputFormatHuman, complytime.OutputFormatText, complytime.OutputFormatJSON} {
		for _, serviceFails := range []bool{false, true} {
			t.Run(format+fmtCleanHookCase(serviceFails, false), func(t *testing.T) {
				outputErr := errors.New("stdout unavailable")
				writer := &cleanFailureWriter{err: outputErr}
				var diagnostics bytes.Buffer
				options := &cleanOptions{format: format, errOut: &diagnostics}
				var serviceErr error
				if serviceFails {
					serviceErr = &workspacecoord.ActivityError{Paths: []string{"exact/record.json"}}
				}
				outcome := evidencecleanup.ExecutionOutcome(nil, serviceErr)
				if !serviceFails {
					outcome = evidencecleanup.ExecutionOutcome(&evidencecleanup.Result{}, nil)
				}
				err := options.writeOutcome(writer, outcome, serviceErr)
				require.ErrorIs(t, err, outputErr)
				assert.Equal(t, 1, writer.calls)
				assert.NotContains(t, diagnostics.String(), "Actually removed:")
				if serviceFails {
					assert.ErrorIs(t, err, serviceErr)
					assert.Contains(t, diagnostics.String(), "exact/record.json")
					assert.Contains(t, diagnostics.String(), "Stop all writers")
					assert.Contains(t, diagnostics.String(), "Rerun preview")
				}
			})
		}
	}
}

func TestCleanOutput_PartialJSONAndSummary(t *testing.T) {
	serviceErr := errors.New("injected removal failure")
	result := &evidencecleanup.Result{Groups: []evidencecleanup.GroupExecution{{
		PartialLoss: true, Failure: serviceErr.Error(), RemovedPaths: []string{"evaluation/removed"},
		Members: []evidencecleanup.MemberResult{
			{Path: "evaluation", Kind: evidencecleanup.MemberEvaluation, Status: evidencecleanup.ExecutionPartial,
				Failure: serviceErr.Error(), RemovedPaths: []string{"evaluation/removed"}},
			{Path: "report", Kind: evidencecleanup.MemberReport, Status: evidencecleanup.ExecutionRetained},
		},
	}}}
	outcome := evidencecleanup.ExecutionOutcome(result, serviceErr)
	for _, verbose := range []bool{false, true} {
		var stdout bytes.Buffer
		options := &cleanOptions{format: complytime.OutputFormatJSON, verbose: verbose}
		require.ErrorIs(t, options.writeOutcome(&stdout, outcome, serviceErr), serviceErr)
		decoded := decodeCleanOutcome(t, stdout.String())
		expectedWire, err := json.Marshal(outcome)
		require.NoError(t, err)
		decodedWire, err := json.Marshal(decoded)
		require.NoError(t, err)
		assert.JSONEq(t, string(expectedWire), string(decodedWire), "process-local ownership is not a wire field")
		assert.Equal(t, 1, *decoded.Totals.Evaluations.Partial)
		assert.Equal(t, 1, *decoded.Totals.Evaluations.Failed)
		assert.Zero(t, *decoded.Totals.Evaluations.Kept)
		assert.Zero(t, *decoded.Totals.Evaluations.Deleted)
		assert.Equal(t, 1, *decoded.Totals.Reports.Kept)
		text := cleanOutcomeText(decoded, verbose)
		assert.Contains(t, text, "Partial: 0 report files and 1 evaluation directory; failed (overlapping): 0 report files and 1 evaluation directory.")
		assert.Contains(t, text, `removed "evaluation/removed"`)
		assert.NotContains(t, text, "Nothing to clean")
	}
}
