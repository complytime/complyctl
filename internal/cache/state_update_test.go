// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cache_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

func seedPendingState(t *testing.T) (*cache.State, string, string) {
	t.Helper()
	dataDir := t.TempDir()
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t, cache.UpdateState(state, dataDir, func(latest *cache.State) error {
		return latest.UpdateComplypackStateWithVerification(
			"pack", "1", cachetest.DigestA, "opa", nil)
	}))
	ps, _ := state.GetComplypackState("pack")
	return state, dataDir, ps.InvalidationToken()
}

func TestCompleteComplypackInvalidation_PreservesNewerUnrelatedState(t *testing.T) {
	stale, dataDir, generation := seedPendingState(t)
	writer, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t, cache.UpdateState(writer, dataDir, func(latest *cache.State) error {
		require.NoError(t, latest.UpdatePolicyStateWithVerification(
			"policy", "2", cachetest.DigestB, nil))
		return latest.UpdateComplypackStateWithVerification(
			"other-pack", "3", cachetest.DigestC, "other", nil)
	}))

	require.NoError(t, cache.CompleteComplypackInvalidation(
		stale, dataDir, "pack", "workspace-a", generation))
	reloaded, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	ps, exists := reloaded.GetPolicyState("policy")
	require.True(t, exists)
	assert.Equal(t, cachetest.DigestB, ps.Digest)
	other, exists := reloaded.GetComplypackState("other-pack")
	require.True(t, exists)
	assert.Equal(t, cachetest.DigestC, other.Digest)
	assert.True(t, reloaded.HasPendingComplypackInvalidation("other-pack", "workspace-a"))
	assert.False(t, reloaded.HasPendingComplypackInvalidation("pack", "workspace-a"))
	assert.True(t, reloaded.HasPendingComplypackInvalidation("pack", "workspace-b"))
}

func TestCompleteComplypackInvalidation_NewerMutationRemainsPending(t *testing.T) {
	stale, dataDir, generation := seedPendingState(t)
	writer, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	// Even the same digest can be re-armed; comparing only digests is unsafe.
	require.NoError(t, cache.UpdateState(writer, dataDir, func(latest *cache.State) error {
		return latest.UpdateComplypackStateWithVerification(
			"pack", "1", cachetest.DigestA, "opa", nil)
	}))
	before, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	require.NoError(t, err)
	err = cache.CompleteComplypackInvalidation(stale, dataDir, "pack", "workspace", generation)
	require.ErrorContains(t, err, "changed during invalidation")
	after, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	assert.True(t, writer.HasPendingComplypackInvalidation("pack", "workspace"))
}

func TestUpdateState_ContentionAndMutationFailurePreserveState(t *testing.T) {
	state, dataDir, _ := seedPendingState(t)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: dataDir, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	closed := false
	t.Cleanup(func() {
		if !closed {
			assert.NoError(t, access.Close())
		}
	})
	called := false
	err = cache.UpdateState(state, dataDir, func(*cache.State) error {
		called = true
		return nil
	})
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.Contains(t, err.Error(), "state store")
	assert.Contains(t, err.Error(), dataDir)
	assert.Contains(t, err.Error(), "another state writer")
	assert.False(t, called)
	require.NoError(t, access.Close())
	closed = true

	before, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	require.NoError(t, err)
	mutationErr := errors.New("mutation refused")
	err = cache.UpdateState(state, dataDir, func(latest *cache.State) error {
		delete(latest.Complypacks, "pack")
		return mutationErr
	})
	require.ErrorIs(t, err, mutationErr)
	after, err := os.ReadFile(filepath.Join(dataDir, "state.json"))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	_, exists := state.GetComplypackState("pack")
	assert.True(t, exists)
}

func TestUpdateState_ConcurrentWritersNeverLoseSuccessfulUpdates(t *testing.T) {
	dataDir := t.TempDir()
	const writers = 12
	successes := make(chan string, writers)
	var group sync.WaitGroup
	for index := range writers {
		group.Go(func() {
			state, err := cache.LoadState(dataDir)
			assert.NoError(t, err)
			if err != nil {
				return
			}
			repository := fmt.Sprintf("policy-%d", index)
			err = cache.UpdateState(state, dataDir, func(latest *cache.State) error {
				return latest.UpdatePolicyStateWithVerification(
					repository, "1", cachetest.DigestA, nil)
			})
			if errors.Is(err, workspacecoord.ErrBusy) {
				return // Contention explicitly refuses the write, never reports success.
			}
			if !assert.NoError(t, err) {
				return
			}
			successes <- repository
		})
	}
	group.Wait()
	close(successes)
	reloaded, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	count := 0
	for repository := range successes {
		count++
		ps, exists := reloaded.GetPolicyState(repository)
		assert.True(t, exists)
		assert.Equal(t, cachetest.DigestA, ps.Digest)
	}
	assert.Positive(t, count, "at least one writer must acquire the lock")
	assert.Len(t, reloaded.Policies, count)
}

func TestCompleteComplypackInvalidation_LegacyMarkerIsWorkspaceScoped(t *testing.T) {
	dataDir := t.TempDir()
	state := &cache.State{Complypacks: map[string]cache.PolicyState{
		"pack": {Digest: cachetest.DigestA, InvalidationPending: true},
	}}
	require.NoError(t, cache.SaveState(state, dataDir))
	ps, _ := state.GetComplypackState("pack")
	generation := ps.InvalidationToken()
	require.NotEmpty(t, generation)
	for _, workspace := range []string{"workspace-b", "workspace-a"} {
		assert.True(t, state.HasPendingComplypackInvalidation("pack", workspace))
		require.NoError(t, cache.CompleteComplypackInvalidation(
			state, dataDir, "pack", workspace, generation))
		assert.False(t, state.HasPendingComplypackInvalidation("pack", workspace))
	}
	reloaded, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	assert.False(t, reloaded.HasPendingComplypackInvalidation("pack", "workspace-a"))
	assert.False(t, reloaded.HasPendingComplypackInvalidation("pack", "workspace-b"))
	assert.True(t, reloaded.HasPendingComplypackInvalidation("pack", "workspace-c"))
}

func TestUpdateState_InvalidStorageRefusesWithoutMutation(t *testing.T) {
	for _, name := range []string{"not-directory", "malformed-state"} {
		t.Run(name, func(t *testing.T) {
			dataDir := t.TempDir()
			if name == "not-directory" {
				dataDir = filepath.Join(dataDir, "file")
				require.NoError(t, os.WriteFile(dataDir, nil, 0600))
			} else {
				require.NoError(t, os.WriteFile(
					filepath.Join(dataDir, "state.json"), []byte("{"), 0600))
			}
			state := &cache.State{}
			called := false
			err := cache.UpdateState(state, dataDir, func(*cache.State) error {
				called = true
				return nil
			})
			require.Error(t, err)
			assert.False(t, called)
			assert.Nil(t, state.Policies)
		})
	}
}
