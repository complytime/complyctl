// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cache_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

func TestSyncPolicy_StateLockPreservesState(t *testing.T) {
	const policyID = "test-policy"
	dataDir := t.TempDir()
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t, state.UpdatePolicyStateWithVerification(
		"unrelated", "2.0.0", cachetest.DigestC, nil))
	require.NoError(t, cache.SaveState(state, dataDir))
	statePath := filepath.Join(dataDir, complytime.StateFileName)
	before, err := os.ReadFile(statePath)
	require.NoError(t, err)
	source := cachetest.NewMockPolicySource()
	source.SeedPolicy(policyID, "1.0.0", cachetest.DigestA)
	syncer := cache.NewSync(cache.NewCache(t.TempDir()), state, source, dataDir, "")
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

	_, err = syncer.SyncPolicy(context.Background(), policyID, "1.0.0")
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.ErrorContains(t, err, "failed to save state after sync")
	after, err := os.ReadFile(statePath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "busy policy sync must not replace shared state")
	reloaded, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	_, exists := reloaded.GetPolicyState(policyID)
	assert.False(t, exists)
	unrelated, exists := reloaded.GetPolicyState("unrelated")
	require.True(t, exists)
	assert.Equal(t, cachetest.DigestC, unrelated.Digest)
	assert.Equal(t, "2.0.0", unrelated.Version)

	require.NoError(t, access.Close())
	closed = true
	_, err = syncer.SyncPolicy(context.Background(), policyID, "1.0.0")
	require.NoError(t, err)
	reloaded, err = cache.LoadState(dataDir)
	require.NoError(t, err)
	policyState, exists := reloaded.GetPolicyState(policyID)
	require.True(t, exists)
	assert.Equal(t, cachetest.DigestA, policyState.Digest)
	assert.Equal(t, "1.0.0", policyState.Version)
	unrelated, exists = reloaded.GetPolicyState("unrelated")
	require.True(t, exists)
	assert.Equal(t, cachetest.DigestC, unrelated.Digest)
}
