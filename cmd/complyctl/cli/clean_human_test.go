// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func cleanSummaryFixture(preview bool, reports, evaluations int) evidencecleanup.Outcome {
	mode := evidencecleanup.ModeExecution
	if preview {
		mode = evidencecleanup.ModePreview
	}
	outcome := evidencecleanup.NewOutcome(&mode)
	zero := 0
	outcome.Groups = []evidencecleanup.OutcomeGroup{}
	outcome.Exclusions = []evidencecleanup.OutcomeExclusion{}
	outcome.Totals = &evidencecleanup.OutcomeTotals{
		Reports:     evidencecleanup.MemberTotals{Deleted: &reports, WouldDelete: &reports, Kept: &evaluations, Partial: &reports, Failed: &evaluations},
		Evaluations: evidencecleanup.MemberTotals{Deleted: &evaluations, WouldDelete: &evaluations, Kept: &reports, Partial: &evaluations, Failed: &reports}}
	if reports == 0 && evaluations == 0 {
		outcome.Totals.Reports.Partial, outcome.Totals.Reports.Failed = &zero, &zero
		outcome.Totals.Evaluations.Partial, outcome.Totals.Evaluations.Failed = &zero, &zero
	}
	return outcome
}

func TestCleanHuman_FormatResolutionMatchesDoctor(t *testing.T) {
	for _, color := range []string{"unset", "", "1", "0", "false"} {
		for _, input := range []string{"", "human", "text", "json", "invalid"} {
			t.Run(fmt.Sprintf("%q/%q", color, input), func(t *testing.T) {
				t.Setenv("NO_COLOR", color)
				if color == "unset" {
					require.NoError(t, os.Unsetenv("NO_COLOR"))
				}
				doctor, doctorErr := resolveFormat(input)
				actual, err := resolveCleanFormat(input)
				if doctorErr != nil {
					require.ErrorContains(t, err, "invalid clean format")
					return
				}
				require.NoError(t, err)
				if doctor == "" {
					doctor = complytime.OutputFormatHuman
				}
				assert.Equal(t, doctor, actual)
				var out bytes.Buffer // No TTY: redirection must not silently force text.
				o := &cleanOptions{format: input}
				require.NoError(t, o.writeOutcome(&out, cleanSummaryFixture(false, 0, 0), nil))
				if actual == "human" {
					assert.Equal(t, 1, strings.Count(out.String(), "✅ Cleanup completed."))
				} else {
					assert.NotContains(t, out.String(), "✅")
					assert.NotContains(t, out.String(), "❌")
				}
				assert.NotContains(t, out.String(), "\x1b")
			})
		}
	}
}

func TestCleanHuman_HeadingsFollowTypedOutcomeNotCounts(t *testing.T) {
	for _, preview := range []bool{false, true} {
		for _, state := range []string{"empty", "deleted", "age-retained", "blocked", "partial", "metadata-failure", "raw-service-error"} {
			t.Run(fmt.Sprintf("%t/%s", preview, state), func(t *testing.T) {
				outcome := cleanSummaryFixture(preview, 0, 0)
				var failure error
				wantFailure := state != "empty" && state != "deleted" && state != "age-retained"
				switch state {
				case "deleted":
					one := 1
					outcome.Totals.Reports.Deleted = &one
					outcome.Totals.Evaluations.Deleted = &one
				case "age-retained":
					outcome.Groups = []evidencecleanup.OutcomeGroup{{Status: evidencecleanup.OutcomeKept,
						Reasons: []evidencecleanup.Reason{{Code: evidencecleanup.CodeAgeNewer, Message: "newer than cutoff"}}}}
				case "blocked":
					outcome.Groups = []evidencecleanup.OutcomeGroup{{Status: evidencecleanup.OutcomeBlocked}}
				case "partial":
					outcome.Groups = []evidencecleanup.OutcomeGroup{{Status: evidencecleanup.OutcomePartial, RemovedPaths: []string{"removed"}}}
				case "metadata-failure":
					outcome.Groups = []evidencecleanup.OutcomeGroup{{Status: evidencecleanup.OutcomeKept,
						Members: []evidencecleanup.OutcomeMember{{Kind: evidencecleanup.MemberMetadata, Status: evidencecleanup.OutcomeFailed,
							Error: &evidencecleanup.OutcomeError{Code: evidencecleanup.CodeRemoval, Message: "metadata unlink failed"}}}}}
				case "raw-service-error":
					failure = errors.New("service refused")
				}
				for _, verbose := range []bool{false, true} {
					var out bytes.Buffer
					err := (&cleanOptions{format: "human", verbose: verbose}).writeOutcome(&out, outcome, failure)
					if failure != nil {
						assert.ErrorIs(t, err, failure)
					} else {
						require.NoError(t, err)
					}
					if wantFailure {
						assert.Equal(t, 1, strings.Count(out.String(), "❌"))
						assert.NotContains(t, out.String(), "✅")
					} else {
						assert.Equal(t, 1, strings.Count(out.String(), "✅"))
						assert.NotContains(t, out.String(), "❌")
					}
					if preview {
						assert.Contains(t, out.String(), "Preview only; no deletion occurred.")
					}
				}
			})
		}
	}
}

func TestCleanHuman_CommandSelectionAndPreviewSnapshot(t *testing.T) {
	workspace := t.TempDir()
	requireCleanSupport(t, workspace)
	unit := addCleanEvaluation(t, workspace, "isolated-human", cleanTestStart)
	addCleanReport(t, workspace, unit)
	before := snapshotCleanWorkspace(t, workspace)
	for _, tc := range []struct{ noColor, format, want string }{
		{"", "", "human"}, {"1", "", "text"}, {"1", "human", "human"},
		{"", "text", "text"}, {"1", "json", "json"}, {"", "auto-empty", "human"}, {"1", "auto-empty", "text"},
	} {
		t.Run(fmt.Sprintf("%s-%s", tc.noColor, tc.format), func(t *testing.T) {
			t.Setenv("NO_COLOR", tc.noColor)
			args := []string{"--workspace", workspace, "--older-than", "30d", "--dry-run", "--debug"}
			if tc.format == "auto-empty" {
				args = append(args, "--format=")
			} else if tc.format != "" {
				args = append(args, "--format", tc.format)
			}
			out, _, err := executeCleanStreams(t, args...)
			require.NoError(t, err)
			if tc.want == "human" {
				assert.Equal(t, 1, strings.Count(out, "✅ Cleanup preview completed."))
			} else {
				assert.NotContains(t, out, "✅")
				assert.NotContains(t, out, "❌")
			}
			if tc.want == "json" {
				decodeCleanOutcome(t, out)
			} else {
				assert.Contains(t, out, "Would delete: 1 report file and 1 evaluation directory.")
			}
			assertCleanWorkspaceUnchanged(t, workspace, before)
		})
	}
}

func TestCleanHuman_ExecutionAndRepeatUseCompletionNotDeletionCount(t *testing.T) {
	workspace := t.TempDir()
	requireCleanSupport(t, workspace)
	unit := addCleanEvaluation(t, workspace, "human-execution", cleanTestStart)
	report := addCleanReport(t, workspace, unit)
	for _, want := range []string{
		"Deleted: 1 report file and 1 evaluation directory.",
		"Deleted: 0 report files and 0 evaluation directories.",
	} {
		out, stderr, err := executeCleanStreams(t, "--workspace", workspace, "--older-than", "30d", "--format", "human")
		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Equal(t, 1, strings.Count(out, "✅ Cleanup completed."))
		assert.NotContains(t, out, "❌")
		assert.Contains(t, out, want)
	}
	assert.NoDirExists(t, filepath.Join(workspace, unit))
	assert.NoFileExists(t, filepath.Join(workspace, report))
}

func TestCleanHuman_AllSummaryCountersHaveIndependentGrammar(t *testing.T) {
	for _, preview := range []bool{false, true} {
		for _, counts := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {1, 2}, {2, 1}, {2, 3}} {
			outcome := cleanSummaryFixture(preview, counts[0], counts[1])
			for _, format := range []string{"text", "human"} {
				var out bytes.Buffer
				require.NoError(t, (&cleanOptions{format: format}).writeOutcome(&out, outcome, nil))
				text := out.String()
				verb := "Deleted"
				if preview {
					verb = "Would delete"
				}
				pair := func(a, b int) string {
					r, e := "report files", "evaluation directories"
					if a == 1 {
						r = "report file"
					}
					if b == 1 {
						e = "evaluation directory"
					}
					return fmt.Sprintf("%d %s and %d %s", a, r, b, e)
				}
				assert.Contains(t, text, verb+": "+pair(counts[0], counts[1])+".")
				assert.Contains(t, text, "Retained (includes blocked): "+pair(counts[1], counts[0])+".")
				if counts[0]+counts[1] > 0 {
					assert.Contains(t, text, "Partial: "+pair(counts[0], counts[1])+"; failed (overlapping): "+pair(counts[1], counts[0])+".")
				}
			}
			var out bytes.Buffer
			require.NoError(t, (&cleanOptions{format: "json"}).writeOutcome(&out, outcome, nil))
			want, err := json.Marshal(evidencecleanup.FinalizeOutcome(outcome))
			require.NoError(t, err)
			assert.Equal(t, string(want)+"\n", out.String(), "JSON bytes do not depend on prose grammar")
		}
	}
	outcome := evidencecleanup.NewOutcome(nil)
	outcome.Totals = &evidencecleanup.OutcomeTotals{}
	text := cleanOutcomeText(outcome, false)
	assert.Contains(t, text, "unknown report files")
	assert.NotContains(t, text, "Nothing to clean")
	assert.Empty(t, cleanHumanHeading(outcome, false), "unknown is not a completed service verdict")
}

func TestCleanHuman_EarlyErrorsUseOneStderrOwnerAndPreserveJSONIntent(t *testing.T) {
	for _, args := range [][]string{
		{"--format", "human"}, {"--format=human", "--unknown"}, {"--unknown", "--format", "human"},
		{"--format=human", "--dry-run=invalid"}, {"--format=human", "--older-than", "0d"},
		nil,
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			out, stderr, err := executeCleanStreams(t, args...)
			require.Error(t, err)
			assert.True(t, CleanupDiagnosticsReported(err))
			assert.Empty(t, out)
			assert.Equal(t, 1, strings.Count(stderr, "❌"), stderr)
			assert.NotContains(t, stderr, "✅")
			assert.NotContains(t, stderr, "0 report")
		})
	}
	for _, args := range [][]string{{"--format=json", "--unknown", "--format=human"},
		{"--format=human", "--unknown", "--format=json"}} {
		out, stderr, err := executeCleanStreams(t, args...)
		require.Error(t, err)
		if args[len(args)-1] == "--format=json" {
			decodeCleanOutcome(t, out)
			assert.Empty(t, stderr)
		} else {
			assert.Empty(t, out)
			assert.Contains(t, stderr, "❌")
		}
	}
	for _, args := range [][]string{{"--format=invalid"}, {"--format"}, {"--format=human", "--", "--format=json"}} {
		out, stderr, err := executeCleanStreams(t, args...)
		require.Error(t, err)
		assert.Empty(t, out)
		if args[0] != "--format=human" {
			assert.False(t, CleanupDiagnosticsReported(err))
			assert.Empty(t, stderr)
		}
	}
}

func TestCleanHuman_HelpCompletionAndOutputFailure(t *testing.T) {
	saveLogger(t)
	cmd := cleanCmd(&Common{})
	completion, ok := cmd.GetFlagCompletionFunc("format")
	require.True(t, ok)
	values, directive := completion(cmd, nil, "")
	assert.Equal(t, []string{"human", "text", "json"}, values)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	out, stderr, err := executeCleanStreams(t, "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "human, text, json")
	assert.NotContains(t, out, "✅")
	assert.NotContains(t, out, "❌")
	assert.Empty(t, stderr)
	for _, format := range []string{"human", "text", "json"} {
		outcome := cleanSummaryFixture(false, 0, 0)
		outcome.RemovedPaths = []string{"evaluation/removed"}
		var stderr bytes.Buffer
		failure := errors.New("destination failed")
		err := (&cleanOptions{format: format, errOut: &stderr}).writeOutcome(cleanFailWriter{err: failure}, outcome, nil)
		require.ErrorIs(t, err, failure)
		assert.False(t, CleanupDiagnosticsReported(err))
		assert.Contains(t, stderr.String(), `removed "evaluation/removed"`)
		assert.NotContains(t, stderr.String(), "✅")
		if format == "human" {
			assert.Equal(t, 1, strings.Count(stderr.String(), "❌"))
		} else {
			assert.NotContains(t, stderr.String(), "❌")
		}
	}
}
