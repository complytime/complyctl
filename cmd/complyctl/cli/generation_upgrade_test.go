// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestEnsureGenerated_UpgradesLegacyTreeOnce(t *testing.T) {
	baseDir, dataDir, cacheDir := t.TempDir(), t.TempDir(), t.TempDir()
	graph := &policy.DependencyGraph{PolicyID: "multi", Assessments: []policy.Assessment{
		{ID: "root-plan", RequirementID: "root-req", EvaluatorID: "opa"},
		{ID: "imported-plan", RequirementID: "imported-req", EvaluatorID: "opa"},
	}}
	treeDigest, err := policy.ResolvedTreeDigest(graph)
	require.NoError(t, err)
	cpDigests := map[string]string{"opa": cachetest.DigestB}
	require.NoError(t, cache.SaveState(&cache.State{
		Policies: map[string]cache.PolicyState{"multi": {Digest: cachetest.DigestA}},
		Complypacks: map[string]cache.PolicyState{
			"packs/opa": {EvaluatorID: "opa", Digest: cachetest.DigestB},
		},
	}, dataDir))
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "opa")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "root-only.rego"),
		[]byte("package root"), 0600))
	genDir := filepath.Join(baseDir, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(genDir, 0750))
	legacyJSON := fmt.Sprintf(`{"policy_id":"multi","policy_digest":%q,
		"complypack_digests":{"opa":%q},"evaluator_ids":["opa"]}`,
		cachetest.DigestA, cachetest.DigestB)
	require.NoError(t, os.WriteFile(filepath.Join(genDir, "multi.json"), []byte(legacyJSON), 0600))
	assert.True(t, evaluatorArtifactsExist(baseDir, []string{"opa"}))

	needs, digest, gotCP, err := checkGenerationFreshness(
		dataDir, baseDir, "multi", "multi", treeDigest, "", []string{"opa"},
	)
	require.NoError(t, err)
	assert.Equal(t, cachetest.DigestA, digest)
	assert.Equal(t, cpDigests, gotCP)
	assert.True(t, needs, "unchanged digests and old artifacts must not bypass imported plans")

	// A missing provider makes attempted regeneration observable without a fake
	// generation implementation. Failure must leave the legacy state stale.
	mgr, err := provider.NewManager(t.TempDir(), nil)
	require.NoError(t, err)
	groups := map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa",
		Configs: []provider.AssessmentConfiguration{
			{PlanID: "root-plan", RequirementID: "root-req"},
			{PlanID: "imported-plan", RequirementID: "imported-req"},
		}}}
	targets := []complytime.TargetConfig{{ID: "target"}}
	err = ensureGenerated(context.Background(), cacheDir, dataDir, baseDir, mgr,
		groups, targets, nil, "multi", "multi", []string{"opa"}, graph, "")
	require.ErrorContains(t, err, `no provider registered for evaluator "opa"`)
	legacy, err := policy.LoadGenerationState(baseDir, "multi")
	require.NoError(t, err)
	assert.False(t, legacy.IsFresh(treeDigest, cpDigests))

	// Exercise the explicit-generate success persistence path, then the same
	// scan freshness/skip path using the on-disk state, not an in-memory stub.
	require.NoError(t, saveGenerationAndPrint(dataDir, baseDir, "multi", "multi", treeDigest,
		[]string{"opa"}, []string{"opa"}, nil))
	current, err := policy.LoadGenerationState(baseDir, "multi")
	require.NoError(t, err)
	assert.True(t, current.IsFresh(treeDigest, cpDigests))
	needs, _, _, err = checkGenerationFreshness(
		dataDir, baseDir, "multi", "multi", treeDigest, "", []string{"opa"},
	)
	require.NoError(t, err)
	assert.False(t, needs, "persisted current tree must remain fresh")
	require.NoError(t, ensureGenerated(context.Background(), cacheDir, dataDir, baseDir, mgr,
		groups, targets, nil, "multi", "multi", []string{"opa"}, graph, ""))

	// An imported plan change invalidates generation even with unchanged OCI digests.
	graph.Assessments[1].Parameters = map[string]string{"mode": "strict"}
	err = ensureGenerated(context.Background(), cacheDir, dataDir, baseDir, mgr,
		groups, targets, nil, "multi", "multi", []string{"opa"}, graph, "")
	require.ErrorContains(t, err, `no provider registered for evaluator "opa"`)
	unchanged, err := policy.LoadGenerationState(baseDir, "multi")
	require.NoError(t, err)
	assert.Equal(t, current, unchanged, "failed regeneration must preserve previous state")
}

func TestEnsureGenerated_InvalidTreePreservesState(t *testing.T) {
	baseDir := t.TempDir()
	state := policy.NewGenerationState("multi", cachetest.DigestA, cachetest.DigestB, nil, nil)
	require.NoError(t, policy.SaveGenerationState(baseDir, "multi", state))
	err := ensureGenerated(context.Background(), t.TempDir(), t.TempDir(), baseDir, nil,
		nil, nil, nil, "multi", "multi", nil, nil, "")
	require.ErrorContains(t, err, "resolved policy tree")
	unchanged, err := policy.LoadGenerationState(baseDir, "multi")
	require.NoError(t, err)
	assert.Equal(t, state, unchanged)
}

func TestRunGeneration_EmptyGroupsDoNotPublishState(t *testing.T) {
	baseDir := t.TempDir()
	err := runGeneration(context.Background(), t.TempDir(), t.TempDir(), baseDir, nil,
		nil, []complytime.TargetConfig{{ID: "target"}},
		map[string]string{complytime.WorkspaceVarKey: baseDir},
		"guidance", "", cachetest.DigestA, nil, nil, "")
	require.NoError(t, err)
	state, err := policy.LoadGenerationState(baseDir, "guidance")
	require.NoError(t, err)
	assert.Nil(t, state, "a no-op must not publish unknown ownership")
	calls := 0
	router := &failingGenerationRouter{generate: func(map[string]string) error {
		calls++
		return nil
	}}
	_, err = generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{{ID: "target"}}, complytime.WithWorkspaceVar(nil, baseDir))
	require.NoError(t, err)
	assert.Equal(t, 1, calls, "a later policy must still reach its provider")
}

func TestSaveGenerationAndPrint_EmptyEvaluatorsDoNotPublishState(t *testing.T) {
	baseDir := t.TempDir()
	err := saveGenerationAndPrint(t.TempDir(), baseDir, "guidance", "guidance",
		cachetest.DigestA, nil, nil, nil)
	require.NoError(t, err)
	state, err := policy.LoadGenerationState(baseDir, "guidance")
	require.NoError(t, err)
	assert.Nil(t, state, "a no-op must not publish unknown ownership")
}

func TestRunGeneration_NoTargetsPreservesState(t *testing.T) {
	baseDir := t.TempDir()
	previous := policy.NewGenerationState("policy", cachetest.DigestA, cachetest.DigestB,
		[]string{"opa"}, nil)
	previous.RequirementScope = "previous-scope"
	require.NoError(t, policy.SaveGenerationState(baseDir, "policy", previous))
	err := runGeneration(context.Background(), t.TempDir(), t.TempDir(), baseDir, nil,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}}, nil,
		map[string]string{complytime.WorkspaceVarKey: baseDir},
		"policy", cachetest.DigestA, cachetest.DigestC, []string{"opa"}, nil, "")
	require.NoError(t, err)
	state, err := policy.LoadGenerationState(baseDir, "policy")
	require.NoError(t, err)
	assert.Equal(t, previous, state)
}

func TestCheckGenerationFreshness_ControlScopeTransitions(t *testing.T) {
	baseDir, dataDir := t.TempDir(), t.TempDir()
	evaluatorIDs := []string{"opa"}
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "opa")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "generated"), nil, 0600))
	require.NoError(t, cache.SaveState(&cache.State{
		Complypacks: map[string]cache.PolicyState{
			"packs/opa":   {EvaluatorID: "opa", Digest: cachetest.DigestA},
			"packs/ampel": {EvaluatorID: "ampel", Digest: cachetest.DigestB},
		},
	}, dataDir))
	treeDigest := cachetest.DigestC
	selection := policy.ControlSelection{Configs: []provider.AssessmentConfiguration{
		{RequirementID: "req-1"}, {RequirementID: "req-2"},
	}}
	equivalent := policy.ControlSelection{Configs: []provider.AssessmentConfiguration{
		{RequirementID: "req-2"}, {RequirementID: "req-1"}, {RequirementID: "req-1"},
	}}
	state := policy.NewGenerationState("multi", "", treeDigest, evaluatorIDs,
		map[string]string{"opa": cachetest.DigestA})

	check := func(scope string, wantRegeneration bool) {
		t.Helper()
		needs, _, digests, err := checkGenerationFreshness(
			dataDir, baseDir, "multi", "multi", treeDigest, scope, evaluatorIDs,
		)
		require.NoError(t, err)
		assert.Equal(t, wantRegeneration, needs)
		assert.Equal(t, map[string]string{"opa": cachetest.DigestA}, digests)
	}
	require.NoError(t, policy.SaveGenerationState(baseDir, "multi", state))
	check("", false)
	check(selection.ScopeDigest(), true)

	state.RequirementScope = selection.ScopeDigest()
	require.NoError(t, policy.SaveGenerationState(baseDir, "multi", state))
	check(equivalent.ScopeDigest(), false)
	check(cachetest.DigestB, true)
	check("", true)
}
