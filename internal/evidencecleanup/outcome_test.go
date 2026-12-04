// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

func TestOutcome_ExactContainedProgressAndIndependentGroups(t *testing.T) {
	f := newExecutionFixture(t)
	independent := addGroupEvaluation(t, f.workspace, "opa", "independent", groupOldStart)
	failure := &os.PathError{Op: "unlink", Path: "second.json", Err: os.ErrPermission}
	var unlinked []string
	result, err := runPrepared(t, f.workspace,
		func(workspace *os.File, path string, identity os.FileInfo) (*removal, error) {
			r, err := prepareRemoval(workspace, path, identity)
			if err != nil {
				return nil, err
			}
			r.unlink = func(parent *os.File, name string, directory bool) error {
				if path == f.evaluations[1] && name == "second.json" {
					return failure
				}
				if err := unlinkRemovalEntry(parent, name, directory); err != nil {
					return err
				}
				removedPath := filepath.Join(path, name)
				if name == "second.json" {
					removedPath = filepath.Join(path, "nested", name)
				}
				if name == filepath.Base(path) {
					removedPath = path
				}
				unlinked = append(unlinked, removedPath)
				return nil
			}
			return r, nil
		})
	require.ErrorIs(t, err, os.ErrPermission)
	var pathError *os.PathError
	require.ErrorAs(t, err, &pathError)
	assert.Same(t, failure, pathError)
	outcome := ExecutionOutcome(result, err)
	assert.Equal(t, unlinked, outcome.RemovedPaths)
	assert.Contains(t, outcome.RemovedPaths, filepath.Join(f.evaluations[1], "first.json"))
	assert.NotContains(t, outcome.RemovedPaths, filepath.Join(f.evaluations[1], "second.json"))
	assert.NotContains(t, outcome.RemovedPaths, f.evaluations[1])
	assert.Equal(t, []string{independent}, outcome.RemovedPaths[len(outcome.RemovedPaths)-1:])
	assert.Equal(t, 2, *outcome.Totals.Evaluations.Deleted)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.Partial)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.Failed)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.Kept)
	assert.Equal(t, 3, *outcome.Totals.Reports.Kept)
	assert.Equal(t, 0, *outcome.Totals.Reports.Deleted)
	require.Len(t, outcome.Groups, 2)
	assert.Equal(t, OutcomePartial, outcome.Groups[0].Status)
	assert.Equal(t, OutcomeDeleted, outcome.Groups[1].Status)
	require.NotNil(t, outcome.Groups[0].Error)
	assert.Equal(t, CodeRemoval, outcome.Groups[0].Error.Code)
	assert.Equal(t, CodeRemoval, outcome.Error.Code)
	require.NotEmpty(t, outcome.Error.Causes)
	for _, report := range f.reports {
		assert.FileExists(t, filepath.Join(f.workspace, report))
	}
}

func TestOutcome_MixedAgeAndSafetyRemainStructured(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	unit := addGroupEvaluation(t, workspace, "ampel", "newer", "20261118T120000Z")
	report := addGroupReport(t, workspace, "newer", filepath.Join(unit, "first.json"))
	require.NoError(t, os.Symlink("first.json", filepath.Join(workspace, unit, "unsafe-link")))
	before := groupSnapshot(t, workspace)
	preview, err := Preview(previewOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	outcome := PreviewOutcome(preview, err)
	require.Len(t, outcome.Groups, 1)
	group := outcome.Groups[0]
	assert.Equal(t, OutcomeBlocked, group.Status)
	codes := []ReasonCode{}
	for _, reason := range group.Reasons {
		codes = append(codes, reason.Code)
	}
	assert.Contains(t, codes, CodeAgeNewer)
	assert.Contains(t, codes, CodeSafety)
	assert.Equal(t, []string{unit, report}, []string{group.Members[0].Path, group.Members[1].Path})
	assert.Equal(t, OutcomeBlocked, group.Members[0].Status)
	assert.Equal(t, 1, *outcome.Totals.Evaluations.Kept)
	assert.Equal(t, []string{}, outcome.RemovedPaths)
	assert.Equal(t, before, groupSnapshot(t, workspace))
	result, err := Run(executionOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	execution := ExecutionOutcome(result, err)
	assert.Equal(t, OutcomeBlocked, execution.Groups[0].Members[0].Status)
	assert.NotNil(t, execution.Groups[0].Error)
	assert.Equal(t, before, groupSnapshot(t, workspace))
}

func TestOutcome_IncompleteInventoryPreservesKnownEntries(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	unit := addGroupEvaluation(t, workspace, "ampel", "old", groupOldStart)
	dir := filepath.Join(workspace, reportDirectory)
	require.NoError(t, os.MkdirAll(dir, 0o700))
	broken := filepath.Join(reportDirectory, "evaluation-log-broken.json")
	require.NoError(t, os.WriteFile(filepath.Join(workspace, broken), []byte("{"), 0o600))
	before := groupSnapshot(t, workspace)
	for _, preview := range []bool{false, true} {
		var outcome Outcome
		if preview {
			result, err := Preview(previewOptions(t, workspace))
			require.Error(t, err)
			require.Nil(t, result, "observations must not expose actionable inventory")
			outcome = PreviewOutcome(result, err)
		} else {
			result, err := Run(executionOptions(t, workspace))
			require.Error(t, err)
			require.Nil(t, result)
			outcome = ExecutionOutcome(result, err)
		}
		require.NotNil(t, outcome.Error)
		assert.Equal(t, CodeDiscovery, outcome.Error.Code)
		assert.Equal(t, []string{broken}, outcome.Error.Paths)
		assert.Nil(t, outcome.Totals)
		assert.NotNil(t, outcome.CapturedTime)
		assert.NotNil(t, outcome.Cutoff)
		assert.Equal(t, workspace, *outcome.Workspace)
		require.Len(t, outcome.Groups, 2)
		paths := []string{}
		for _, group := range outcome.Groups {
			assert.Equal(t, OutcomeBlocked, group.Status)
			assert.Nil(t, group.Error, "global discovery detail belongs only to /error")
			require.NotEmpty(t, group.Reasons)
			assert.Equal(t, CodeDiscovery, group.Reasons[0].Code)
			assert.Equal(t, "inventory incomplete; see /error", group.Reasons[0].Message)
			for _, member := range group.Members {
				paths = append(paths, member.Path)
			}
		}
		assert.ElementsMatch(t, []string{unit, broken}, paths)
		assert.Equal(t, []OutcomeExclusion{}, outcome.Exclusions)
		assert.Equal(t, []string{}, outcome.RemovedPaths)
		assert.Equal(t, before, groupSnapshot(t, workspace))
	}
}

func TestOutcome_UnknownVersusKnownEmptyAndRecovery(t *testing.T) {
	outcome := NewOutcome(nil)
	data, err := json.Marshal(outcome)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	for _, field := range []string{"workspace", "captured_time", "cutoff", "totals", "groups", "exclusions", "mode", "error"} {
		assert.Nil(t, fields[field], field)
	}
	assert.Equal(t, []any{}, fields["removed_paths"])
	outcome = ExecutionOutcome(&Result{}, nil)
	assert.Equal(t, []OutcomeGroup{}, outcome.Groups)
	assert.Equal(t, []OutcomeExclusion{}, outcome.Exclusions)
	assert.Zero(t, *outcome.Totals.Reports.Deleted)
	assert.Zero(t, *outcome.Totals.Evaluations.Kept)
	activity := &workspacecoord.ActivityError{Paths: []string{"exact/record.json"}}
	detail := DescribeError(errors.Join(activity, os.ErrPermission), CodeCoordination)
	assert.Equal(t, CodeCoordination, detail.Code)
	assert.Equal(t, activity.Paths, detail.Paths)
	// Normalization retains the typed activity context once, followed by both
	// terminal causes, rather than embedding a joined descendant message.
	require.Len(t, detail.Causes, 3)
	assert.Equal(t, CodeCoordination, detail.Causes[0].Code)
	assert.Equal(t, activity.Paths, detail.Causes[0].Paths)
	assert.NotEmpty(t, detail.Causes[0].RecoverySteps)
	assert.Equal(t, workspacecoord.ErrUnresolvedActivity.Error(), detail.Causes[1].Message)
	assert.Equal(t, os.ErrPermission.Error(), detail.Causes[2].Message)
	assert.NotEmpty(t, detail.RecoverySteps)
	assert.Contains(t, detail.RecoverySteps[0], "Stop all writers")
	assert.Nil(t, DescribeError(nil, CodeRemoval))
}

func TestOutcome_AgeCodesAndUniqueCounts(t *testing.T) {
	age, err := NewAgeWindow(AgeOptions{OlderThan: "24h", Clock: &previewClock{now: groupAge(t).CapturedAt()}})
	require.NoError(t, err)
	for _, test := range []struct {
		start  time.Time
		reason string
		code   ReasonCode
	}{
		{age.Cutoff(), "", CodeAgeCutoff},
		{age.Cutoff().Add(time.Second), "", CodeAgeNewer},
		{age.CapturedAt().Add(time.Second), "", CodeAgeFuture},
		{time.Time{}, "", CodeAgeInvalid},
		{time.Time{}, "impossible timestamp", CodeAgeInvalid},
	} {
		code, message := ageBlocker(Evaluation{StartedAt: test.start, Reason: test.reason}, *age)
		assert.Equal(t, test.code, code)
		assert.NotEmpty(t, message)
	}
	assert.Equal(t, "1-day", ageThresholdText(*age))
	for _, duration := range []string{"2h", "3m"} {
		window, err := NewAgeWindow(AgeOptions{OlderThan: duration, Clock: &previewClock{now: groupAge(t).CapturedAt()}})
		require.NoError(t, err)
		assert.Contains(t, []string{"2-hour", "3-minute"}, ageThresholdText(*window))
	}
	members := []OutcomeMember{
		{Path: "report", Kind: MemberReport, Status: OutcomeDeleted},
		{Path: "partial", Kind: MemberEvaluation, Status: OutcomePartial, Error: &OutcomeError{}},
		{Path: "failed", Kind: MemberEvaluation, Status: OutcomeFailed},
		{Path: "kept", Kind: MemberEvaluation, Status: OutcomeKept},
	}
	totals := outcomeTotals([]OutcomeGroup{{Members: members}, {Members: slices.Clone(members)}})
	assert.Equal(t, 1, *totals.Reports.Deleted)
	assert.Equal(t, 1, *totals.Evaluations.Partial)
	assert.Equal(t, 2, *totals.Evaluations.Failed)
	assert.Equal(t, 1, *totals.Evaluations.Kept)
}

func TestOutcome_PreparationFailureIsNotRemovalFailure(t *testing.T) {
	f := newExecutionFixture(t)
	before := groupSnapshot(t, f.workspace)
	result, err := runPrepared(t, f.workspace,
		func(workspace *os.File, path string, identity os.FileInfo) (*removal, error) {
			if path == f.reports[0] {
				return nil, os.ErrPermission
			}
			return prepareRemoval(workspace, path, identity)
		})
	require.ErrorIs(t, err, os.ErrPermission)
	outcome := ExecutionOutcome(result, err)
	require.Len(t, outcome.Groups, 1)
	assert.Equal(t, OutcomeBlocked, outcome.Groups[0].Status)
	assert.Equal(t, []string{}, outcome.RemovedPaths)
	for _, member := range outcome.Groups[0].Members {
		assert.Equal(t, OutcomeBlocked, member.Status)
		for _, reason := range member.Reasons {
			assert.Equal(t, CodeAccess, reason.Code)
		}
		if member.Path == f.reports[0] {
			require.NotNil(t, member.Error)
			assert.Equal(t, CodeAccess, member.Error.Code)
		}
	}
	assert.Equal(t, before, groupSnapshot(t, f.workspace))
}

func TestOutcome_EquivalentDurationPlans(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	age := groupAge(t)
	for index, start := range []time.Time{age.Cutoff().Add(-time.Second), age.Cutoff(), age.Cutoff().Add(time.Second)} {
		addGroupEvaluation(t, workspace, "ampel", []string{"before", "equal", "after"}[index],
			start.Format("20060102T150405Z"))
	}
	var baseline Outcome
	for _, threshold := range []string{"30d", "720h", "43200m"} {
		options := previewOptions(t, workspace)
		options.OlderThan = threshold
		result, err := Preview(options)
		require.NoError(t, err)
		outcome := PreviewOutcome(result, err)
		if threshold == "30d" {
			baseline = outcome
		} else {
			assert.Equal(t, baseline, outcome)
		}
		assert.Equal(t, 1, *outcome.Totals.Evaluations.WouldDelete)
		assert.Equal(t, 2, *outcome.Totals.Evaluations.Kept)
	}
}

func TestOutcome_MemberScopedBlockers(t *testing.T) {
	// One shared evaluation and many reports model the retained-inventory case
	// that previously copied every report's blocker onto every group member.
	const reportCount = 10000
	planned, executed := sharedBlockerFixture(reportCount)
	for _, test := range []struct {
		name  string
		build func() OutcomeGroup
	}{
		{"preview", func() OutcomeGroup { return plannedOutcome(planned) }},
		{"execution", func() OutcomeGroup { return executionOutcomeGroup(executed) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			group := test.build()
			require.Len(t, group.Members, reportCount+1)
			require.Len(t, group.Reasons, reportCount+1)
			assert.Equal(t, OutcomeBlocked, group.Status)
			assert.Equal(t, []Reason{}, group.Members[0].Reasons)
			assert.Nil(t, group.Members[0].Error, "shared retention is not a member failure")
			reasonCount := 0
			for index, member := range group.Members[1:] {
				expected := 1
				if index == 0 {
					expected++
				}
				require.Len(t, member.Reasons, expected)
				for _, reason := range member.Reasons {
					assert.Equal(t, []string{member.Path}, reason.Paths)
				}
				reasonCount += len(member.Reasons)
				require.NotNil(t, member.Error)
				assert.Equal(t, CodeDiscovery, member.Error.Code)
				assert.Equal(t, []string{member.Path}, member.Error.Paths)
				assert.Equal(t, OutcomeBlocked, member.Status)
			}
			assert.Equal(t, reportCount+1, reasonCount)
			assert.Equal(t, CodeAgeInvalid, group.Members[1].Reasons[1].Code)
			require.NotNil(t, group.Error)
			require.Len(t, group.Error.Causes, reportCount)
			require.Len(t, group.Error.Paths, reportCount)
			for _, cause := range group.Error.Causes {
				assert.Empty(t, cause.Causes, "combined errors must not repeat preceding paths")
			}
			data, err := json.Marshal(group)
			require.NoError(t, err)
			// Each report contributes one group reason, one member reason, and
			// bounded error detail; no member/blocker product reaches the wire.
			assert.Less(t, len(data), reportCount*2000)
			t.Logf("%d reports: %d member reasons, %d JSON bytes", reportCount, reasonCount, len(data))
		})
	}
}

func sharedBlockerFixture(reportCount int) (PlannedGroup, GroupExecution) {
	planned := PlannedGroup{Members: []PlannedMember{{Path: "evaluation", Kind: MemberEvaluation}}}
	executed := GroupExecution{Members: []MemberResult{{Path: "evaluation", Kind: MemberEvaluation}}}
	for index := range reportCount {
		path := fmt.Sprintf("report-%05d", index)
		planned.Members = append(planned.Members, PlannedMember{Path: path, Kind: MemberReport})
		executed.Members = append(executed.Members, MemberResult{Path: path, Kind: MemberReport})
		planned.Blockers = append(planned.Blockers, GroupBlocker{
			Path: path, Reason: "missing contained evidence", Code: CodeDiscovery})
	}
	// Multiple blockers on one path must retain their order and classification.
	planned.Blockers = append(planned.Blockers, GroupBlocker{
		Path: "report-00000", Reason: "age unavailable", Code: CodeAgeInvalid, AgeExclusion: true})
	executed.Blockers = planned.Blockers
	return planned, executed
}

func BenchmarkOutcome_SharedBlockers(b *testing.B) {
	for _, reportCount := range []int{100, 1000, 10000} {
		planned, executed := sharedBlockerFixture(reportCount)
		for _, test := range []struct {
			name  string
			build func() OutcomeGroup
		}{
			{"preview", func() OutcomeGroup { return plannedOutcome(planned) }},
			{"execution", func() OutcomeGroup { return executionOutcomeGroup(executed) }},
		} {
			b.Run(fmt.Sprintf("%s/%d", test.name, reportCount), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					test.build()
				}
			})
		}
	}
}

func TestOutcome_OwnerModeAccessFailure(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	unit := addGroupEvaluation(t, workspace, "ampel", "restricted", groupOldStart)
	report := addGroupReport(t, workspace, "restricted", filepath.Join(unit, "first.json"))
	nested := filepath.Join(workspace, unit, "nested")
	require.NoError(t, os.Chmod(nested, 0o500))
	t.Cleanup(func() { require.NoError(t, os.Chmod(nested, 0o700)) })
	before := groupSnapshot(t, workspace)
	preview, err := Preview(previewOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	previewOutcome := PreviewOutcome(preview, err)
	result, err := Run(executionOptions(t, workspace))
	require.ErrorIs(t, err, ErrPreflightBlocked)
	for _, outcome := range []Outcome{previewOutcome, ExecutionOutcome(result, err)} {
		require.Len(t, outcome.Groups, 1)
		group := outcome.Groups[0]
		assert.Equal(t, OutcomeBlocked, group.Status)
		require.Len(t, group.Reasons, 1)
		assert.Equal(t, CodeAccess, group.Reasons[0].Code)
		assert.Equal(t, []string{unit, filepath.Join(unit, "nested")}, group.Reasons[0].Paths)
		require.NotNil(t, group.Error)
		assert.Equal(t, CodeAccess, group.Error.Code)
		require.Len(t, group.Members, 2)
		assert.Equal(t, unit, group.Members[0].Path)
		assert.Equal(t, group.Reasons, group.Members[0].Reasons)
		require.NotNil(t, group.Members[0].Error)
		assert.Equal(t, CodeAccess, group.Members[0].Error.Code)
		assert.Equal(t, report, group.Members[1].Path)
		assert.Equal(t, []Reason{}, group.Members[1].Reasons)
		assert.Nil(t, group.Members[1].Error)
		assert.Equal(t, []string{}, outcome.RemovedPaths)
	}
	assert.Equal(t, before, groupSnapshot(t, workspace))
}
