// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiagnosticIdentity_RuntimeCauseMirrorsAndIndependentClose(t *testing.T) {
	const path = ".complytime/scan/evaluation-log-example.json"
	unlink := &os.PathError{Op: "unlink", Path: path, Err: errors.New("removal denied")}
	closeFailure := &os.PathError{Op: "close", Path: path, Err: errors.New("descriptor release failed")}
	// Match removeGroupMember's typed annotation and executeGroup's deferred
	// errors.Join of that removal error with subsequent descriptor-close errors.
	primary := &failureContext{code: CodeRemoval, paths: []string{path}, diagnosticCause: unlink,
		cause: fmt.Errorf("remove member: %w", unlink)}
	combined := errors.Join(primary, closeFailure)
	result := &Result{Groups: []GroupExecution{{Failure: combined.Error(), cause: combined,
		Members: []MemberResult{{Path: path, Kind: MemberReport, Failure: unlink.Error(), cause: unlink}}}}}
	outcome := ExecutionOutcome(result, combined)
	member := outcome.Groups[0].Members[0].Error
	require.True(t, member.DiagnosticID.Valid())
	group := outcome.Groups[0].Error.Details()
	envelope := outcome.Error.Details()
	require.Len(t, group, 2)
	require.Len(t, envelope, 2)
	assert.True(t, member.DiagnosticID == group[0].DiagnosticID)
	assert.True(t, member.DiagnosticID == envelope[0].DiagnosticID)
	assert.True(t, member.DiagnosticID != envelope[1].DiagnosticID)
	assert.True(t, group[1].DiagnosticID == envelope[1].DiagnosticID)
	assert.Equal(t, group[0].Code, group[1].Code)
	assert.Equal(t, group[0].Paths, group[1].Paths)
	assert.ErrorIs(t, combined, unlink)
	assert.ErrorIs(t, combined, closeFailure)
	wire, err := json.Marshal(outcome)
	require.NoError(t, err)
	assert.NotContains(t, string(wire), "DiagnosticID")
	assert.NotContains(t, string(wire), "ContextOnly")
}

func TestDiagnosticIdentity_PreflightChecksShareOnlyTheirOwnMirrors(t *testing.T) {
	const path = ".complytime/scan/evaluation-log-example.json"
	planned := planGroup(Group{Reports: []ManagedReport{{Path: path}}, Blockers: []GroupBlocker{
		{Path: path, Code: CodeSafety, Reason: "owner validation failed"},
		{Path: path, Code: CodeSafety, Reason: "descriptor validation failed"},
	}})
	result := &PreviewResult{Workspace: "workspace", Groups: []PlannedGroup{planned}}
	outcome := PreviewOutcome(result, previewBlockerError(result))
	group := outcome.Groups[0]
	require.Len(t, group.Reasons, 2)
	first, second := group.Reasons[0].DiagnosticID, group.Reasons[1].DiagnosticID
	assert.True(t, first.Valid())
	assert.True(t, second.Valid())
	assert.True(t, first != second, "same code/path is not the same check")
	want := map[DiagnosticID]bool{first: true, second: true}
	for _, projection := range []*OutcomeError{group.Error, group.Members[0].Error, outcome.Error} {
		details := projection.Details()
		require.Len(t, details, 2)
		for _, detail := range details {
			assert.True(t, want[detail.DiagnosticID])
		}
	}
}
