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

	"github.com/complytime/complyctl/internal/workspacecoord"
)

type countedAggregate struct {
	children []error
	calls    *int
}

func (e *countedAggregate) Error() string {
	*e.calls++
	return "aggregate message must not be expanded"
}

func (e *countedAggregate) Unwrap() []error { return e.children }

func TestDescribeError_NestedJoinsPreserveTypedLeaves(t *testing.T) {
	first := &os.PathError{Op: "unlink", Path: "first/\xff", Err: os.ErrPermission}
	second := &os.PathError{Op: "open", Path: "second/\xfe", Err: os.ErrNotExist}
	joined := fmt.Errorf("outer operation: %w", errors.Join(
		fmt.Errorf("first operation: %w", first),
		errors.Join(nil, fmt.Errorf("second operation: %w", second))))
	observed := observeContext(joined, "workspace", AgeWindow{}, CodeRemoval)
	assert.ErrorIs(t, observed, os.ErrPermission)
	assert.ErrorIs(t, observed, os.ErrNotExist)
	var actual *os.PathError
	require.ErrorAs(t, observed, &actual)
	assert.Same(t, first, actual)
	detail := DescribeError(observed, CodeRemoval)
	assert.Equal(t, combinedCleanupMessage, detail.Message)
	assert.Equal(t, []string{first.Path, second.Path}, detail.Paths)
	require.Len(t, detail.Causes, 2)
	assert.Equal(t, "first operation: "+first.Error(), detail.Causes[0].Message)
	assert.Equal(t, "second operation: "+second.Error(), detail.Causes[1].Message)
	assert.Equal(t, os.ErrPermission.Error(), detail.Causes[0].Causes[0].Message)
	outcome := NewOutcome(nil)
	outcome.Error = detail
	assertPathByteWire(t, FinalizeOutcome(outcome), map[string]string{
		"/error/paths/0": first.Path, "/error/paths/1": second.Path,
		"/error/causes/0/paths/0": first.Path, "/error/causes/1/paths/0": second.Path,
	})
	activity := &workspacecoord.ActivityError{Paths: []string{"activity/\xff"}}
	recovery := DescribeError(fmt.Errorf("coordinate: %w", errors.Join(first, activity)), CodeRemoval)
	assert.Equal(t, CodeCoordination, recovery.Code)
	assert.Equal(t, []string{first.Path, activity.Paths[0]}, recovery.Paths)
	assert.NotEmpty(t, recovery.RecoverySteps)
	assert.NotEmpty(t, recovery.Causes[1].RecoverySteps)
}

func TestDescribeError_LeftDeepInputHasFlatBoundedOutput(t *testing.T) {
	// Validate the small graph first: an unfixed implementation fails here,
	// before the larger regression could create quadratic retained strings.
	for _, count := range []int{64, 10000} {
		calls := 0
		var joined error
		for index := range count {
			leaf := &os.PathError{Op: "read", Path: fmt.Sprintf("report-%05d", index), Err: os.ErrPermission}
			joined = &countedAggregate{children: []error{joined, leaf}, calls: &calls}
		}
		detail := DescribeError(joined, CodeAccess)
		require.Zero(t, calls, "aggregate Error() must never be evaluated")
		require.Len(t, detail.Causes, count)
		require.Len(t, detail.Paths, count)
		for index, cause := range detail.Causes {
			assert.Equal(t, []string{fmt.Sprintf("report-%05d", index)}, cause.Paths)
			require.Len(t, cause.Causes, 1)
			assert.Empty(t, cause.Causes[0].Causes)
		}
		data, err := json.Marshal(detail)
		require.NoError(t, err)
		assert.Less(t, len(data), count*1000)
	}
}
