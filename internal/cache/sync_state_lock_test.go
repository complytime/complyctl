// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cache_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2"
	"oras.land/oras-go/v2/content"
	ocistore "oras.land/oras-go/v2/content/oci"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

func TestSyncPolicy_StateLockPreservesState(t *testing.T) {
	const (
		policyID = "test-policy"
		payloadA = "original policy content"
		payloadB = "refreshed policy content"
	)
	layout := t.TempDir()
	store, err := ocistore.New(layout)
	require.NoError(t, err)
	manifestA, layerA := pushStateLockPolicy(t, store, payloadA)
	manifestB, layerB := pushStateLockPolicy(t, store, payloadB)
	require.NotEqual(t, manifestA.Digest, manifestB.Digest)

	dataDir := t.TempDir()
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	policyCache := cache.NewCache(t.TempDir())
	source := cache.NewLocalPolicySource(layout)
	syncer := cache.NewSync(policyCache, state, source, dataDir, "")
	activePath := policyCache.PolicyStorePath(policyID)
	a, b := manifestA.Digest.String(), manifestB.Digest.String()
	fetched, err := syncer.SyncPolicy(t.Context(), policyID, a)
	require.NoError(t, err)
	require.True(t, fetched)
	assertCachedPolicyContent(t, activePath, manifestA, layerA, payloadA)

	statePath := filepath.Join(dataDir, complytime.StateFileName)
	before, err := os.ReadFile(statePath)
	require.NoError(t, err)
	indexPath := filepath.Join(activePath, ocispec.ImageIndexFile)
	beforeIndex, err := os.ReadFile(indexPath)
	require.NoError(t, err)
	snapshot, err := json.Marshal(state)
	require.NoError(t, err)
	release := holdPolicyStateLock(t, dataDir)

	fetched, err = syncer.SyncPolicy(t.Context(), policyID, b)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.False(t, fetched)
	after, err := os.ReadFile(statePath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "busy policy sync must not replace shared state")
	afterIndex, err := os.ReadFile(indexPath)
	require.NoError(t, err)
	assert.Equal(t, beforeIndex, afterIndex, "busy policy sync must not change the active index")
	current, err := json.Marshal(state)
	require.NoError(t, err)
	assert.Equal(t, snapshot, current, "busy policy sync must not change its caller's snapshot")
	assertCachedPolicyContent(t, activePath, manifestA, layerA, payloadA)

	release()
	fetched, err = syncer.SyncPolicy(t.Context(), policyID, a)
	require.NoError(t, err)
	assert.False(t, fetched, "requesting original policy should still be a cache hit")
	assertCachedPolicyContent(t, activePath, manifestA, layerA, payloadA)

	writer, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t, cache.UpdateState(writer, dataDir, func(latest *cache.State) error {
		return latest.UpdatePolicyStateWithVerification("unrelated", "2.0.0", cachetest.DigestC, nil)
	}))
	latest, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	wantUnrelated, exists := latest.GetPolicyState("unrelated")
	require.True(t, exists)
	fetched, err = syncer.SyncPolicy(t.Context(), policyID, b)
	require.NoError(t, err)
	require.True(t, fetched)
	assertCachedPolicyContent(t, activePath, manifestB, layerB, payloadB)

	reloaded, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	policyState, exists := reloaded.GetPolicyState(policyID)
	require.True(t, exists)
	assert.Equal(t, b, policyState.Digest)
	assert.Equal(t, b, policyState.Version)
	unrelated, exists := reloaded.GetPolicyState("unrelated")
	require.True(t, exists)
	assert.Equal(t, wantUnrelated, unrelated)
	callerPolicy, exists := state.GetPolicyState(policyID)
	require.True(t, exists)
	assert.Equal(t, b, callerPolicy.Digest)
}

func TestSyncPolicy_StateLockRefusalDoesNotInstall(t *testing.T) {
	const policyID = "test-policy"
	layout, manifest, _ := createLocalPolicyLayout(t, t.Context())
	dataDir := t.TempDir()
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	policyCache := cache.NewCache(t.TempDir())
	syncer := cache.NewSync(policyCache, state, cache.NewLocalPolicySource(layout), dataDir, "")
	holdPolicyStateLock(t, dataDir)

	fetched, err := syncer.SyncPolicy(t.Context(), policyID, manifest)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.False(t, fetched)
	_, err = os.Lstat(policyCache.PolicyStorePath(policyID))
	assert.ErrorIs(t, err, os.ErrNotExist, "busy first sync must not create an active store")
	assert.NoFileExists(t, filepath.Join(dataDir, complytime.StateFileName))
	assert.Empty(t, state.Policies)
}

func pushStateLockPolicy(t *testing.T, store *ocistore.Store, payload string) (
	manifest, layer ocispec.Descriptor,
) {
	t.Helper()
	layer, err := oras.PushBytes(t.Context(), store, "application/vnd.complytime.policy.layer.v1",
		[]byte(payload))
	require.NoError(t, err)
	manifest, err = oras.PackManifest(t.Context(), store, oras.PackManifestVersion1_1,
		"application/vnd.complytime.policy.v1",
		oras.PackManifestOptions{Layers: []ocispec.Descriptor{layer}})
	require.NoError(t, err)
	return manifest, layer
}

func assertCachedPolicyContent(
	t *testing.T, path string, manifest, layer ocispec.Descriptor, payload string,
) {
	t.Helper()
	store, err := ocistore.NewFromFS(t.Context(), os.DirFS(path))
	require.NoError(t, err)
	_, err = store.Resolve(t.Context(), manifest.Digest.String())
	require.NoError(t, err, "active policy cache must resolve %s", manifest.Digest)
	bytes, err := content.FetchAll(t.Context(), store, layer)
	require.NoError(t, err)
	assert.Equal(t, payload, string(bytes))
}

func holdPolicyStateLock(t *testing.T, dataDir string) func() {
	t.Helper()
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: dataDir, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	closed := false
	release := func() {
		if !closed {
			closed = true
			require.NoError(t, access.Close())
		}
	}
	t.Cleanup(release)
	return release
}
