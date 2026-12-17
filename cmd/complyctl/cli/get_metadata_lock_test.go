// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gemaraproj/go-gemara/bundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	ocistore "oras.land/oras-go/v2/content/oci"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/log"
)

func TestSyncPolicies_MetadataStateLockPreservesState(t *testing.T) {
	const repository = "policies/test"
	ctx := context.Background()
	layout := t.TempDir()
	store, err := ocistore.New(layout)
	require.NoError(t, err)
	content := &bundle.Bundle{
		Source: bundle.File{Name: "root.yaml", Type: "Policy", Data: []byte(`metadata: {id: root, type: Policy}
title: Current title
adherence:
  assessment-plans: [{id: root-plan, requirement-id: root-req}]
`)},
	}
	desc, err := bundle.Pack(ctx, store, content)
	require.NoError(t, err)
	options := &getOptions{cacheDir: t.TempDir(), dataDir: t.TempDir(), fromOCILayout: layout}
	config := &complytime.WorkspaceConfig{Policies: []complytime.PolicyEntry{{
		ID: "test", URL: "registry.invalid/" + repository + "@" + desc.Digest.String(),
	}}}
	require.NoError(t, options.syncPolicies(ctx, config, nil, nil))
	state, err := cache.LoadState(options.dataDir)
	require.NoError(t, err)
	state.SetPolicyMetadata(repository, "Stale title", "", 0, 0)
	require.NoError(t, cache.SaveState(state, options.dataDir))
	statePath := filepath.Join(options.dataDir, complytime.StateFileName)
	before, err := os.ReadFile(statePath)
	require.NoError(t, err)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: options.dataDir, Mode: workspacecoord.Exclusive,
	})
	require.NoError(t, err)
	closed := false
	t.Cleanup(func() {
		if !closed {
			assert.NoError(t, access.Close())
		}
	})
	var warnings bytes.Buffer
	previousLogger := logger
	logger = log.NewLogger(&warnings)
	t.Cleanup(func() { logger = previousLogger })

	// Matching policy content skips SyncPolicy's state write. Only the stale
	// metadata requests a write, whose busy refusal remains warning-only.
	require.NoError(t, options.syncPolicies(ctx, config, nil, nil))
	assert.Contains(t, warnings.String(), "Failed to save metadata state")
	after, err := os.ReadFile(statePath)
	require.NoError(t, err)
	assert.Equal(t, before, after, "metadata refusal and removed batch flush must not save")
	reloaded, err := cache.LoadState(options.dataDir)
	require.NoError(t, err)
	policyState, exists := reloaded.GetPolicyState(repository)
	require.True(t, exists)
	assert.Equal(t, "Stale title", policyState.PolicyTitle)
	assert.Equal(t, desc.Digest.String(), policyState.Digest)

	require.NoError(t, access.Close())
	closed = true
	require.NoError(t, options.syncPolicies(ctx, config, nil, nil))
	reloaded, err = cache.LoadState(options.dataDir)
	require.NoError(t, err)
	policyState, exists = reloaded.GetPolicyState(repository)
	require.True(t, exists)
	assert.Equal(t, "Current title", policyState.PolicyTitle)
	assert.Equal(t, desc.Digest.String(), policyState.Digest)
	assert.Equal(t, 1, policyState.AssessmentCount)
}
