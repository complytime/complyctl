// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

const (
	us3Repository = "registry.example.com/packs/opa"
	us3Evaluator  = "opa"
	us3PolicyID   = "test-policy"
)

func us3Workspace(t *testing.T) string {
	t.Helper()
	workspace, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return workspace
}

// seedUS3Invalidation seeds a workspace whose complypack cache entry carries
// a legacy pending-invalidation marker, which current hosts still honor,
// plus the generated artifacts and generation state that invalidation must
// remove. The cached digest matches the remote digest, so the helper-level
// tests below stand in for that retry: they call completeComplypackInvalidation
// directly with fetched=false instead of running SyncComplypack's incremental
// skip. The end-to-end wiring through syncComplypacks is covered by
// TestComplypackInvalidation_SyncBusyThenRetry, including the generation
// metadata current writers leave after a busy failure.
func seedUS3Invalidation(
	t *testing.T, evaluatorID string, pending bool,
) (baseDir, dataDir string) {
	t.Helper()
	baseDir = us3Workspace(t)
	dataDir = t.TempDir()

	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, us3Evaluator)
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "scan-config.json"), []byte("{}"), 0600))

	require.NoError(t, policy.SaveGenerationState(baseDir, us3PolicyID, &policy.GenerationState{
		PolicyID:     us3PolicyID,
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{us3Evaluator},
	}))

	state := &cache.State{Complypacks: map[string]cache.PolicyState{
		us3Repository: {
			Version:             "1.0.0",
			Digest:              cachetest.DigestB,
			EvaluatorID:         evaluatorID,
			InvalidationPending: pending,
		},
	}}
	require.NoError(t, cache.SaveState(state, dataDir))
	return baseDir, dataDir
}

func us3StateJSON(t *testing.T, dataDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir, complytime.StateFileName))
	require.NoError(t, err)
	return string(raw)
}

func us3ArtifactsRemoved(t *testing.T, baseDir string) {
	t.Helper()
	assert.NoDirExists(t, filepath.Join(baseDir, complytime.WorkspaceDir, us3Evaluator),
		"evaluator artifact dir must be removed")
	gen, err := policy.LoadGenerationState(baseDir, us3PolicyID)
	require.NoError(t, err)
	assert.Nil(t, gen, "generation state must be removed")
}

func us3ArtifactsIntact(t *testing.T, baseDir string) {
	t.Helper()
	assert.DirExists(t, filepath.Join(baseDir, complytime.WorkspaceDir, us3Evaluator),
		"evaluator artifact dir must be preserved")
	gen, err := policy.LoadGenerationState(baseDir, us3PolicyID)
	require.NoError(t, err)
	require.NotNil(t, gen)
}

// TestComplypackInvalidation_BusyThenRetry covers spec 006 US3 scenarios 1
// and 2 (FR-012..FR-014, SC-006, tasks T026/T024) at the helper level: while
// a shared workspace lock is held, completeComplypackInvalidation called with
// fetched=false — the outcome a retrying SyncComplypack reports via its
// incremental skip — fails ErrBusy, keeps the persisted pending marker, and
// leaves artifacts and generation state in place; after the lock is released,
// the same retry call still invalidates and clears the marker on disk. The
// production wiring that produces this fetched=false retry is exercised
// end-to-end by TestComplypackInvalidation_SyncBusyThenRetry.
//
// T028: this test exercises pure lock contention. The unresolved-activity
// branch is covered by TestComplypackInvalidation_UnresolvedActivityRequiresRecovery;
// US1's TestProviderCommands_HandledVersusUncertain covers Describe recovery.
func TestComplypackInvalidation_BusyThenRetry(t *testing.T) {
	baseDir, dataDir := seedUS3Invalidation(t, us3Evaluator, true)

	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: baseDir, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)

	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)

	// Busy attempt: a prior get already mutated the cache, so the retry
	// enters with fetched=false and only the pending marker requesting work.
	err = completeComplypackInvalidation(state, us3Repository, baseDir, dataDir, false)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.Contains(t, err.Error(), "workspace is busy")
	assert.Contains(t, err.Error(), "invalidation is pending")
	assert.Contains(t, err.Error(), "complyctl get")
	assert.Contains(t, err.Error(),
		"pending invalidation from an earlier update",
		"a fetched=false retry must not claim the pack was updated now")
	assert.NotContains(t, err.Error(), "updated",
		"the retry error must attribute the update to the earlier invocation")

	// The busy failure must not clear the marker or remove anything.
	assert.True(t, state.HasPendingComplypackInvalidation(us3Repository, baseDir))
	assert.Contains(t, us3StateJSON(t, dataDir), "invalidation_pending")
	us3ArtifactsIntact(t, baseDir)

	require.NoError(t, access.Close())

	// Retry as a fresh get invocation would: reload state from disk.
	state, err = cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t,
		completeComplypackInvalidation(state, us3Repository, baseDir, dataDir, false))

	assert.False(t, state.HasPendingComplypackInvalidation(us3Repository, baseDir),
		"successful invalidation must clear the marker")
	assert.Contains(t, us3StateJSON(t, dataDir), "invalidation_completed",
		"the workspace completion must be persisted")
	us3ArtifactsRemoved(t, baseDir)
}

// TestComplypackInvalidation_UnresolvedActivityRequiresRecovery pins FR-021:
// an activity record must fail loudly without clearing pending invalidation,
// and retry succeeds only after the operator resolves the activity.
func TestComplypackInvalidation_UnresolvedActivityRequiresRecovery(t *testing.T) {
	baseDir, dataDir := seedUS3Invalidation(t, us3Evaluator, true)
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: baseDir, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)
	closed := false
	t.Cleanup(func() {
		if !closed {
			assert.NoError(t, access.Close())
		}
	})
	activity, err := access.BeginActivity(workspacecoord.ActivityOptions{
		Operation: workspacecoord.OperationScan, StartedAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	require.NoError(t, access.Close())
	closed = true
	recordBefore, err := os.ReadFile(activity.Path())
	require.NoError(t, err)
	stateBefore := us3StateJSON(t, dataDir)

	for range 2 {
		state, err := cache.LoadState(dataDir)
		require.NoError(t, err)
		err = completeComplypackInvalidation(state, us3Repository, baseDir, dataDir, false)
		require.ErrorIs(t, err, workspacecoord.ErrUnresolvedActivity)
		assert.NotErrorIs(t, err, workspacecoord.ErrBusy)
		assert.Contains(t, err.Error(), "resolve the reported workspace coordination problem")
		assert.Contains(t, err.Error(), "invalidation is pending")
		assert.Contains(t, err.Error(), "then rerun `complyctl get`")
		assert.NotContains(t, err.Error(), "will complete it")
		assert.True(t, state.HasPendingComplypackInvalidation(us3Repository, baseDir))
		assert.Equal(t, stateBefore, us3StateJSON(t, dataDir))
		us3ArtifactsIntact(t, baseDir)
		recordAfter, err := os.ReadFile(activity.Path())
		require.NoError(t, err)
		assert.Equal(t, recordBefore, recordAfter)
	}

	// No providers were started and no writers exist in this isolated fixture.
	// Simulate manual recovery of only the exact record created by this test.
	require.NoError(t, os.Remove(activity.Path()))
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t,
		completeComplypackInvalidation(state, us3Repository, baseDir, dataDir, false))
	assert.False(t, state.HasPendingComplypackInvalidation(us3Repository, baseDir))
	us3ArtifactsRemoved(t, baseDir)
}

// TestCompleteComplypackInvalidation_Decision pins the fetched-or-pending
// decision table (T023/T024/T025): a fresh fetch invalidates, a fresh fetch on
// top of a pending marker invalidates and clears, a pending marker alone
// invalidates despite fetched=false, neither is a no-op, and an entry without
// an evaluator-id clears the marker instead of invalidating.
func TestCompleteComplypackInvalidation_Decision(t *testing.T) {
	tests := []struct {
		name             string
		evaluatorID      string
		pending          bool
		fetched          bool
		wantInvalidated  bool
		wantPendingAfter bool
	}{
		{
			name:            "fresh fetch invalidates without a marker",
			evaluatorID:     us3Evaluator,
			fetched:         true,
			wantInvalidated: true,
		},
		{
			name:             "fresh fetch with a pending marker invalidates and clears",
			evaluatorID:      us3Evaluator,
			pending:          true,
			fetched:          true,
			wantInvalidated:  true,
			wantPendingAfter: false,
		},
		{
			name:             "pending marker invalidates on matching digest",
			evaluatorID:      us3Evaluator,
			pending:          true,
			wantInvalidated:  true,
			wantPendingAfter: false,
		},
		{
			name:        "neither fetched nor pending is a no-op",
			evaluatorID: us3Evaluator,
		},
		{
			name:             "empty evaluator clears the marker",
			evaluatorID:      "",
			pending:          true,
			wantPendingAfter: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseDir, dataDir := seedUS3Invalidation(t, tt.evaluatorID, tt.pending)

			state, err := cache.LoadState(dataDir)
			require.NoError(t, err)
			require.NoError(t,
				completeComplypackInvalidation(state, us3Repository, baseDir, dataDir, tt.fetched))

			if tt.wantInvalidated {
				us3ArtifactsRemoved(t, baseDir)
			} else {
				us3ArtifactsIntact(t, baseDir)
			}
			reloaded, err := cache.LoadState(dataDir)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPendingAfter,
				reloaded.HasPendingComplypackInvalidation(us3Repository, baseDir))
		})
	}
}

// TestCompleteComplypackInvalidation_SelfHealBackstop pins the
// defense-in-depth backstop (spec 006 US3 scenario 3, task T027): even if a
// stale generation state survived a missed invalidation, a subsequent scan
// regenerates because the recorded complypack digest no longer matches the
// cache. TestNeedsRegeneration_ComplypackDigestChanged covers the same
// invariant for the generic regeneration path.
func TestCompleteComplypackInvalidation_SelfHealBackstop(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "opa")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(
		filepath.Join(evalDir, "policy.rego"), []byte("package test"), 0600))

	genState := policy.NewGenerationState(us3PolicyID, cachetest.DigestA, cachetest.DigestA,
		[]string{"opa"}, map[string]string{"opa": cachetest.DigestB})
	current := map[string]string{"opa": cachetest.DigestC}

	assert.False(t, genState.IsFresh(cachetest.DigestA, current),
		"mismatched complypack digest must not be fresh")
	assert.True(t, needsRegeneration(baseDir, genState, cachetest.DigestA, current, "opa"),
		"a subsequent scan must regenerate on complypack digest mismatch")
}

// TestComplypackInvalidation_SyncSkipKeepsPendingMarker pins the caller
// obligation documented on SyncComplypack: the incremental-skip path reports
// fetched=false without touching state, so the persisted pending marker
// survives it and get's retry decision can still act on the marker
// (FR-012/FR-013, task T024).
func TestComplypackInvalidation_SyncSkipKeepsPendingMarker(t *testing.T) {
	layoutPath, digestValue := createLocalComplypackLayoutForCLI(t)
	cacheDir := t.TempDir()
	dataDir := t.TempDir()

	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	source := cache.NewLocalComplypackSource(layoutPath)
	syncer := cache.NewComplypackSync(
		cache.NewComplypackCache(cacheDir, state), state, source, dataDir, "")

	// Fresh fetch: mutates cache/state and marks invalidation pending.
	fetched, err := syncer.SyncComplypack(context.Background(), "packs/pack", digestValue)
	require.NoError(t, err)
	assert.True(t, fetched, "a first sync with no cached entry must fetch")
	require.True(t, state.HasPendingComplypackInvalidation("packs/pack", cacheDir),
		"the fetch must mark invalidation pending")
	stateAfterFetch := us3StateJSON(t, dataDir)
	assert.Contains(t, stateAfterFetch, "invalidation_generation",
		"SyncComplypack must persist the marker with the mutation")

	// Retry as the next get invocation would: reload state from disk; the
	// digest already matches and the cache exists, so SyncComplypack takes
	// the incremental skip. The skip must not clear or alter the marker.
	retryState, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	retrySyncer := cache.NewComplypackSync(
		cache.NewComplypackCache(cacheDir, retryState), retryState, source, dataDir, "")
	fetched, err = retrySyncer.SyncComplypack(context.Background(), "packs/pack", digestValue)
	require.NoError(t, err)
	assert.False(t, fetched, "a matching digest with cached content must skip")

	assert.True(t, retryState.HasPendingComplypackInvalidation("packs/pack", cacheDir),
		"the incremental skip must leave the pending marker set")
	assert.Equal(t, stateAfterFetch, us3StateJSON(t, dataDir),
		"the incremental skip must not rewrite state.json")
}

// TestComplypackInvalidation_SyncBusyThenRetry drives the real get wiring
// (syncComplypacks -> syncSingleComplypack -> SyncComplypack ->
// completeComplypackInvalidation) against a local OCI layout, so deleting the
// completeComplypackInvalidation call in syncSingleComplypack fails this test:
// the busy attempt would silently leave the marker and stale artifacts, and
// the retry would skip invalidation because nothing requests it. Covers spec
// 006 US3 scenarios 1 and 2 end-to-end (FR-012..FR-014, SC-006, task T026).
func TestComplypackInvalidation_SyncBusyThenRetry(t *testing.T) {
	layoutPath, digestValue := createLocalComplypackLayoutForCLI(t)
	guard := installLocalModeInitializerGuards(t)
	baseDir := us3Workspace(t)
	options := &getOptions{
		cacheDir:      t.TempDir(),
		dataDir:       t.TempDir(),
		fromOCILayout: layoutPath,
	}
	config := &complytime.WorkspaceConfig{Complypacks: []complytime.PolicyEntry{{
		ID:  "pack",
		URL: "registry.example.com/packs/pack@" + digestValue,
	}}}

	// Stale generated artifacts from an earlier scan of this evaluator.
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "io.complytime.test")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(
		filepath.Join(evalDir, "scan-config.json"), []byte("{}"), 0600))
	require.NoError(t, policy.SaveGenerationState(baseDir, us3PolicyID, &policy.GenerationState{
		PolicyID:     us3PolicyID,
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{"io.complytime.test"},
	}))

	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: baseDir, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)

	// Busy get: the fetch itself succeeds — SyncComplypack persists the
	// cache/state mutation with the pending marker — then invalidation fails
	// ErrBusy and get fails closed with the fresh-mutation wording.
	err = options.syncComplypacks(context.Background(), config, baseDir, nil, nil)
	require.ErrorIs(t, err, workspacecoord.ErrBusy)
	assert.Contains(t, err.Error(), "complypack packs/pack updated",
		"a fresh fetch must be reported as an update in this invocation")
	assert.Contains(t, us3StateJSON(t, options.dataDir), "invalidation_generation",
		"the busy failure must leave the persisted marker behind")
	assert.DirExists(t, evalDir)
	gen, genErr := policy.LoadGenerationState(baseDir, us3PolicyID)
	require.NoError(t, genErr)
	require.NotNil(t, gen)

	require.NoError(t, access.Close())

	// Retry after release: the cached digest already matches, so
	// SyncComplypack reports the incremental skip (fetched=false); the
	// persisted marker must still drive invalidation, artifact removal, and
	// the marker clear.
	require.NoError(t,
		options.syncComplypacks(context.Background(), config, baseDir, nil, nil))
	reloaded, err := cache.LoadState(options.dataDir)
	require.NoError(t, err)
	assert.False(t, reloaded.HasPendingComplypackInvalidation("packs/pack", baseDir),
		"the retried invalidation must persist this workspace's completion")
	assert.NoDirExists(t, evalDir)
	gen, genErr = policy.LoadGenerationState(baseDir, us3PolicyID)
	require.NoError(t, genErr)
	assert.Nil(t, gen)
	assertLocalModeInitializersUnused(t, guard)
}

func TestCompletedComplypackInvalidation_DirectoryIdentity(t *testing.T) {
	workspace := us3Workspace(t)
	alias := filepath.Join(t.TempDir(), "alias")
	require.NoError(t, os.Symlink(workspace, alias))
	const generation = "current"
	for _, tt := range []struct {
		name      string
		completed string
		token     string
		workspace string
		want      bool
		wantError bool
	}{
		{name: "exact path", completed: workspace, token: generation, workspace: workspace, want: true},
		{name: "same directory", completed: alias, token: generation, workspace: workspace, want: true},
		{name: "different directory", completed: t.TempDir(), token: generation, workspace: workspace},
		{name: "old generation", completed: alias, token: "old", workspace: workspace},
		{name: "deleted completion", completed: filepath.Join(workspace, "gone"),
			token: generation, workspace: workspace},
		{name: "missing selection", completed: alias, token: generation,
			workspace: filepath.Join(workspace, "gone"), wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ps := cache.PolicyState{
				InvalidationGeneration: generation,
				InvalidationCompleted:  map[string]string{tt.completed: tt.token},
			}
			completed, err := completedComplypackInvalidation(ps, tt.workspace)
			if tt.wantError {
				require.ErrorContains(t, err, "inspect invalidation workspace")
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, completed)
		})
	}
	completed, err := completedComplypackInvalidation(cache.PolicyState{}, workspace)
	require.NoError(t, err)
	assert.False(t, completed, "no recorded mutation means no completion to reuse")
}

func TestComplypackInvalidation_CaseAliasKeepsGeneratedArtifacts(t *testing.T) {
	parent := us3Workspace(t)
	workspace := filepath.Join(parent, "Workspace")
	require.NoError(t, os.Mkdir(workspace, 0750))
	alias := filepath.Join(parent, strings.ToLower(filepath.Base(workspace)))
	original, err := os.Stat(workspace)
	require.NoError(t, err)
	alternate, err := os.Stat(alias)
	if os.IsNotExist(err) {
		t.Skip("native case-insensitive filesystem required for a real case alias")
	}
	require.NoError(t, err)
	require.True(t, os.SameFile(original, alternate))

	_, dataDir := seedUS3Invalidation(t, us3Evaluator, true)
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t,
		completeComplypackInvalidation(state, us3Repository, workspace, dataDir, false))
	// Simulate a subsequent generate. A get through a case alias must not
	// remove these fresh artifacts or write another completion for this mutation.
	evalDir := filepath.Join(workspace, complytime.WorkspaceDir, us3Evaluator)
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	artifact := filepath.Join(evalDir, "fresh.json")
	require.NoError(t, os.WriteFile(artifact, []byte("fresh"), 0600))
	before := us3StateJSON(t, dataDir)
	require.NoError(t,
		completeComplypackInvalidation(state, us3Repository, alias, dataDir, false))
	content, err := os.ReadFile(artifact)
	require.NoError(t, err)
	assert.Equal(t, "fresh", string(content))
	assert.Equal(t, before, us3StateJSON(t, dataDir))
	ps, _ := state.GetComplypackState(us3Repository)
	assert.Len(t, ps.InvalidationCompleted, 1)
}

func TestComplypackInvalidation_DistinctCaseSensitiveWorkspaces(t *testing.T) {
	parent := us3Workspace(t)
	first, second := filepath.Join(parent, "Workspace"), filepath.Join(parent, "workspace")
	require.NoError(t, os.Mkdir(first, 0750))
	if err := os.Mkdir(second, 0750); os.IsExist(err) {
		t.Skip("native case-sensitive filesystem required for distinct case spellings")
	} else {
		require.NoError(t, err)
	}
	_, dataDir := seedUS3Invalidation(t, us3Evaluator, true)
	state, err := cache.LoadState(dataDir)
	require.NoError(t, err)
	for _, workspace := range []string{first, second} {
		evalDir := filepath.Join(workspace, complytime.WorkspaceDir, us3Evaluator)
		require.NoError(t, os.MkdirAll(evalDir, 0750))
		require.NoError(t,
			completeComplypackInvalidation(state, us3Repository, workspace, dataDir, false))
		assert.NoDirExists(t, evalDir)
	}
	ps, _ := state.GetComplypackState(us3Repository)
	assert.Len(t, ps.InvalidationCompleted, 2)
}

func TestComplypackInvalidation_WorkspacesKeepIndependentRetries(t *testing.T) {
	layoutPath, digestValue := createLocalComplypackLayoutForCLI(t)
	guard := installLocalModeInitializerGuards(t)
	options := &getOptions{
		cacheDir: t.TempDir(), dataDir: t.TempDir(), fromOCILayout: layoutPath,
	}
	config := &complytime.WorkspaceConfig{Complypacks: []complytime.PolicyEntry{{
		ID: "pack", URL: "registry.example.com/packs/pack@" + digestValue,
	}}}
	workspaceA, workspaceB := us3Workspace(t), us3Workspace(t)
	const evaluator = "io.complytime.test"
	for _, workspace := range []string{workspaceA, workspaceB} {
		require.NoError(t, os.MkdirAll(
			filepath.Join(workspace, complytime.WorkspaceDir, evaluator), 0750))
		require.NoError(t, policy.SaveGenerationState(workspace, us3PolicyID,
			&policy.GenerationState{
				PolicyID: us3PolicyID, PolicyDigest: cachetest.DigestA,
				EvaluatorIDs: []string{evaluator},
			}))
	}
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: workspaceA, Mode: workspacecoord.Shared,
	})
	require.NoError(t, err)
	closed := false
	t.Cleanup(func() {
		if !closed {
			assert.NoError(t, access.Close())
		}
	})
	require.ErrorIs(t,
		options.syncComplypacks(context.Background(), config, workspaceA, nil, nil),
		workspacecoord.ErrBusy)

	require.NoError(t,
		options.syncComplypacks(context.Background(), config, workspaceB, nil, nil))
	assert.NoDirExists(t, filepath.Join(workspaceB, complytime.WorkspaceDir, evaluator))
	assert.DirExists(t, filepath.Join(workspaceA, complytime.WorkspaceDir, evaluator))
	state, err := cache.LoadState(options.dataDir)
	require.NoError(t, err)
	assert.True(t, state.HasPendingComplypackInvalidation("packs/pack", workspaceA))
	assert.False(t, state.HasPendingComplypackInvalidation("packs/pack", workspaceB))

	require.NoError(t, access.Close())
	closed = true
	alias := filepath.Join(t.TempDir(), "workspace-alias")
	require.NoError(t, os.Symlink(workspaceA, alias))
	require.NoError(t,
		options.syncComplypacks(context.Background(), config, alias, nil, nil))
	assert.NoDirExists(t, filepath.Join(workspaceA, complytime.WorkspaceDir, evaluator))
	generation, err := policy.LoadGenerationState(workspaceA, us3PolicyID)
	require.NoError(t, err)
	assert.Nil(t, generation)
	state, err = cache.LoadState(options.dataDir)
	require.NoError(t, err)
	assert.False(t, state.HasPendingComplypackInvalidation("packs/pack", workspaceA))
	ps, _ := state.GetComplypackState("packs/pack")
	assert.Len(t, ps.InvalidationCompleted, 2, "aliases must share one completion identity")
	assertLocalModeInitializersUnused(t, guard)
}
