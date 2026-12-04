// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func TestCleanDetails_IndependentServiceErrorsAtSamePathAndCode(t *testing.T) {
	const path = ".complytime/scan/evaluation-log-example.json"
	unlink := &os.PathError{Op: "unlink", Path: path, Err: errors.New("report removal denied")}
	closeFailure := &os.PathError{Op: "close", Path: path, Err: errors.New("descriptor release failed")}
	combined := errors.Join(unlink, closeFailure)
	// Use the public service projection, not a hand-built Outcome. The raw join
	// retains both operations; the member separately records its removal error.
	// Companion service tests exercise the producer's private cause identities.
	outcome := evidencecleanup.ExecutionOutcome(&evidencecleanup.Result{
		Groups: []evidencecleanup.GroupExecution{{Failure: "group removal incomplete",
			Members: []evidencecleanup.MemberResult{{Path: path, Kind: evidencecleanup.MemberReport,
				Failure: unlink.Error(), Status: evidencecleanup.ExecutionRetained}}}},
	}, combined)
	wire, err := json.Marshal(outcome)
	require.NoError(t, err)
	assert.Contains(t, string(wire), "descriptor release failed")
	for _, verbose := range []bool{false, true} {
		t.Run(strconv.FormatBool(verbose), func(t *testing.T) {
			text := cleanOutcomeText(outcome, verbose)
			assert.Equal(t, 1, strings.Count(text, "report removal denied"), text)
			assert.Equal(t, 1, strings.Count(text, "descriptor release failed"), text)
			assert.Equal(t, 1, strings.Count(text, strconv.Quote(path)), text)
		})
	}
}

func TestCleanDetails_PathMatcherIsBuiltOnceForWholeRender(t *testing.T) {
	for _, shared := range []bool{false, true} {
		for _, verbose := range []bool{false, true} {
			outcome := diagnosticScalingOutcome(10000, shared)
			builds, patternArguments := 0, 0
			var text strings.Builder
			cleanDetailsTextWithReplacer(&text, outcome, verbose, func(pairs ...string) *strings.Replacer {
				builds++
				patternArguments += len(pairs)
				return strings.NewReplacer(pairs...)
			})
			assert.Equal(t, 1, builds, "one matcher build, not one all-path sort/scan per cause")
			assert.Equal(t, 4*10000, patternArguments, "quoted/raw old-new pairs once per unique path")
			wantCauses := 10000
			if shared {
				wantCauses = 1
			}
			assert.Equal(t, wantCauses, strings.Count(text.String(), "[FAIL]"))
			assert.Equal(t, 10000, strings.Count(text.String(), "\n  p"), "each path has one owning listing")
		}
	}
}

func TestCleanDetails_BlockedDoesNotMeanEveryMemberErrorWasReported(t *testing.T) {
	const path = ".complytime/scan/evaluation-log-blocked.json"
	outcome := evidencecleanup.ExecutionOutcome(&evidencecleanup.Result{
		Groups: []evidencecleanup.GroupExecution{{
			Blockers: []evidencecleanup.GroupBlocker{{Path: path, Code: evidencecleanup.CodeSafety,
				Reason: "independent ownership check failed"}},
			Members: []evidencecleanup.MemberResult{{Path: path, Kind: evidencecleanup.MemberReport,
				Failure: "independent descriptor validation failed"}},
		}},
	}, evidencecleanup.ErrPreflightBlocked)
	require.Equal(t, evidencecleanup.OutcomeBlocked, outcome.Groups[0].Status)
	require.Equal(t, evidencecleanup.CodeSafety, outcome.Groups[0].Members[0].Error.Code)
	for _, verbose := range []bool{false, true} {
		text := cleanOutcomeText(outcome, verbose)
		assert.Equal(t, 1, strings.Count(text, "independent ownership check failed"), text)
		assert.Equal(t, 1, strings.Count(text, "independent descriptor validation failed"), text)
	}
}

func TestCleanDetails_GenuinePreflightReasonAndErrorMirrorsAppearOnce(t *testing.T) {
	const path = ".complytime/scan/evaluation-log-preflight.json"
	outcome := evidencecleanup.PreviewOutcome(&evidencecleanup.PreviewResult{
		Groups: []evidencecleanup.PlannedGroup{{
			Blockers: []evidencecleanup.GroupBlocker{{Path: path, Code: evidencecleanup.CodeDiscovery,
				Reason: "report has no establishable evaluation age"}},
			Members: []evidencecleanup.PlannedMember{{Path: path, Kind: evidencecleanup.MemberReport}},
		}},
	}, evidencecleanup.ErrPreflightBlocked)
	for _, verbose := range []bool{false, true} {
		text := cleanOutcomeText(outcome, verbose)
		assert.Equal(t, 1, strings.Count(text, "report has no establishable evaluation age"), text)
		assert.Equal(t, 1, strings.Count(text, strconv.Quote(path)), text)
	}
}

func diagnosticScalingOutcome(count int, shared bool) evidencecleanup.Outcome {
	group := evidencecleanup.OutcomeGroup{Status: evidencecleanup.OutcomeFailed}
	for i := range count {
		path := fmt.Sprintf(".complytime/scan/evaluation-log-%05d.json", i)
		message := "shared actionable failure"
		if !shared {
			message = fmt.Sprintf("independent actionable failure %05d", i)
		}
		group.Members = append(group.Members, evidencecleanup.OutcomeMember{Path: path,
			Kind: evidencecleanup.MemberReport, Status: evidencecleanup.OutcomeFailed,
			Error: &evidencecleanup.OutcomeError{Code: evidencecleanup.CodeRemoval,
				Message: message, Paths: []string{path}}})
	}
	return evidencecleanup.Outcome{Groups: []evidencecleanup.OutcomeGroup{group}}
}

func BenchmarkCleanDetailsDistinctCauses(b *testing.B) { benchmarkCleanDiagnostics(b, false) }
func BenchmarkCleanDetailsSharedCause(b *testing.B)    { benchmarkCleanDiagnostics(b, true) }

func benchmarkCleanDiagnostics(b *testing.B, shared bool) {
	for _, count := range []int{100, 1000, 10000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			outcome := diagnosticScalingOutcome(count, shared)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				_ = cleanOutcomeText(outcome, false)
			}
		})
	}
}
