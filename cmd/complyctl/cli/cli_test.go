// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gemaraproj/go-gemara"
	"github.com/hashicorp/go-hclog"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/internal/terminal"
	"github.com/complytime/complyctl/internal/version"
	"github.com/complytime/complyctl/pkg/log"
	"github.com/complytime/complyctl/pkg/provider"
	"github.com/complytime/complypack/pkg/complypack"
)

func chdirTemp(t *testing.T) {
	t.Helper()
	orig, err := os.Getwd()
	require.NoError(t, err)
	tmp := t.TempDir()
	require.NoError(t, os.Chdir(tmp))
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func writeWorkspaceConfig(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile("complytime.yaml", []byte(content), 0600))
}

const minimalConfig = `policies:
  - url: registry.example.com/policies/test-policy:v1.0
    id: test-policy
targets:
  - id: local
    policies:
      - test-policy
    variables:
      profile: test
`

// --- scanOptions tests ---

func TestScanOptions_Run_NoWorkspace(t *testing.T) {
	chdirTemp(t)
	o := &scanOptions{
		Common:  &Common{},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to load workspace config")
}

func TestScanOptions_Run_NoTargets(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, `policies:
  - url: registry.example.com/policies/test:v1.0
targets: []
`)
	o := &scanOptions{
		Common:  &Common{},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no targets")
}

func TestScanOptions_Run_PolicyNotFound(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &scanOptions{
		Common:   &Common{},
		policyID: "nonexistent-policy",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in config")
}

func TestScanOptions_Validate_InvalidFormat(t *testing.T) {
	o := &scanOptions{formats: []string{"xml"}}
	err := o.validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid format")
}

func TestScanOptions_Validate_ValidFormats(t *testing.T) {
	for _, tc := range []struct {
		name    string
		formats []string
	}{
		{"empty", nil},
		{"oscal", []string{"oscal"}},
		{"pretty", []string{"pretty"}},
		{"sarif", []string{"sarif"}},
		{"multiple", []string{"oscal", "sarif"}},
		{"all_three", []string{"oscal", "pretty", "sarif"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := &scanOptions{formats: tc.formats}
			assert.NoError(t, o.validate(), "formats %v should be valid", tc.formats)
		})
	}
}

func TestScanOptions_ResolveFormats_AllExpansion(t *testing.T) {
	o := &scanOptions{formats: []string{"all"}}
	require.NoError(t, o.validate())
	o.resolveFormats()
	assert.ElementsMatch(t, []string{"oscal", "pretty", "sarif"}, o.formats,
		"all should expand to all concrete formats")
}

func TestScanOptions_Validate_AllWithSpecificFormat(t *testing.T) {
	o := &scanOptions{formats: []string{"all", "oscal"}}
	err := o.validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be combined")
}

func TestScanOptions_Validate_DuplicateFormat(t *testing.T) {
	o := &scanOptions{formats: []string{"oscal", "oscal"}}
	err := o.validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate format")
}

func TestScanOptions_Validate_DuplicateAll(t *testing.T) {
	o := &scanOptions{formats: []string{"all", "all"}}
	err := o.validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate format",
		"duplicate all should report 'duplicate' not 'cannot be combined'")
}

func TestValidateLogFormat_ValidValues(t *testing.T) {
	for _, f := range []string{"yaml", "json"} {
		assert.NoError(t, validateLogFormat(f), "log format %q should be valid", f)
	}
}

func TestValidateLogFormat_InvalidValues(t *testing.T) {
	for _, f := range []string{"xml", "YAML", "JSON", "csv", ""} {
		err := validateLogFormat(f)
		require.Error(t, err, "log format %q should be invalid", f)
		assert.Contains(t, err.Error(), "invalid log format")
	}
}

func TestValidateLogFormat_UsesConstants(t *testing.T) {
	// Verify the function accepts the named constants.
	assert.NoError(t, validateLogFormat(complytime.EvalLogFormatYAML))
	assert.NoError(t, validateLogFormat(complytime.EvalLogFormatJSON))
}

func TestResolveLogFormat_EnvVarApplied(t *testing.T) {
	t.Setenv(complytime.EvalLogFormatEnvVar, "json")
	got := resolveLogFormat("yaml", false)
	assert.Equal(t, "json", got, "env var should override default when flag is not set")
	assert.NoError(t, validateLogFormat(got))
}

func TestResolveLogFormat_FlagPrecedence(t *testing.T) {
	t.Setenv(complytime.EvalLogFormatEnvVar, "json")
	got := resolveLogFormat("yaml", true)
	assert.Equal(t, "yaml", got, "flag value should take precedence over env var")
	assert.NoError(t, validateLogFormat(got))
}

func TestResolveLogFormat_InvalidEnvVar(t *testing.T) {
	t.Setenv(complytime.EvalLogFormatEnvVar, "xml")
	got := resolveLogFormat("yaml", false)
	assert.Equal(t, "xml", got, "invalid env var value should pass through for validation")
	err := validateLogFormat(got)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid log format")
}

func TestResolveLogFormat_EmptyEnvVar(t *testing.T) {
	t.Setenv(complytime.EvalLogFormatEnvVar, "")
	got := resolveLogFormat("yaml", false)
	assert.Equal(t, "yaml", got, "empty env var should leave default intact")
}

// --- target resolution tests ---

// multiPolicyConfig has a target referencing two policies for disambiguation tests.
const multiPolicyConfig = `policies:
  - url: registry.example.com/policies/nist:v1.0
    id: nist
  - url: registry.example.com/policies/cis:v1.0
    id: cis
targets:
  - id: prod
    policies:
      - nist
      - cis
    variables:
      env: production
  - id: staging
    policies:
      - nist
    variables:
      env: staging
`

func TestResolveTarget_Found(t *testing.T) {
	cfg := &complytime.WorkspaceConfig{
		Targets: []complytime.TargetConfig{
			{ID: "prod", Policies: []string{"nist"}},
			{ID: "staging", Policies: []string{"nist"}},
		},
	}
	target, err := resolveTarget(cfg, "prod")
	require.NoError(t, err)
	assert.Equal(t, "prod", target.ID)
}

func TestResolveTarget_SelectsByIDNotName(t *testing.T) {
	cfg := &complytime.WorkspaceConfig{
		Targets: []complytime.TargetConfig{
			{ID: "soar-1", Name: "APP-001", Policies: []string{"nist"}},
			{ID: "APP-001", Policies: []string{"nist"}},
		},
	}
	target, err := resolveTarget(cfg, "APP-001")
	require.NoError(t, err)
	assert.Equal(t, "APP-001", target.ID)
}

func TestResolveTarget_NotFound(t *testing.T) {
	cfg := &complytime.WorkspaceConfig{
		Targets: []complytime.TargetConfig{
			{ID: "prod", Policies: []string{"nist"}},
			{ID: "staging", Policies: []string{"nist"}},
		},
	}
	_, err := resolveTarget(cfg, "nonexistent")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.Contains(t, err.Error(), "prod")
	assert.Contains(t, err.Error(), "staging")
}

func TestResolvePolicy_BothTargetAndPolicyID_Valid(t *testing.T) {
	target := &complytime.TargetConfig{
		ID:       "prod",
		Policies: []string{"nist", "cis"},
	}
	policyID, err := resolvePolicy(target, "nist")
	require.NoError(t, err)
	assert.Equal(t, "nist", policyID)
}

func TestResolvePolicy_BothTargetAndPolicyID_Mismatch(t *testing.T) {
	target := &complytime.TargetConfig{
		ID:       "prod",
		Policies: []string{"nist"},
	}
	_, err := resolvePolicy(target, "cis")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not reference policy")
	assert.Contains(t, err.Error(), "nist")
}

func TestResolvePolicy_TargetOnly_SinglePolicy(t *testing.T) {
	target := &complytime.TargetConfig{
		ID:       "staging",
		Policies: []string{"nist"},
	}
	policyID, err := resolvePolicy(target, "")
	require.NoError(t, err)
	assert.Equal(t, "nist", policyID)
}

func TestResolvePolicy_TargetOnly_MultiplePolicies(t *testing.T) {
	target := &complytime.TargetConfig{
		ID:       "prod",
		Policies: []string{"nist", "cis"},
	}
	_, err := resolvePolicy(target, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "multiple policies")
	assert.Contains(t, err.Error(), "nist")
	assert.Contains(t, err.Error(), "cis")
}

func TestResolvePolicy_TargetOnly_ZeroPolicies(t *testing.T) {
	target := &complytime.TargetConfig{
		ID:       "empty",
		Policies: []string{},
	}
	_, err := resolvePolicy(target, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no policies configured")
}

func TestResolvePolicy_NeitherTargetNorPolicyID(t *testing.T) {
	_, err := resolvePolicy(nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "specify a target or --policy-id")
}

func TestResolvePolicy_PolicyIDOnly(t *testing.T) {
	policyID, err := resolvePolicy(nil, "nist")
	require.NoError(t, err)
	assert.Equal(t, "nist", policyID)
}

// TestScanOptions_Run_TargetNotFound verifies that specifying a nonexistent
// target produces an error listing available target IDs.
func TestScanOptions_Run_TargetNotFound(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &scanOptions{
		Common:  &Common{},
		target:  "nonexistent",
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.Contains(t, err.Error(), "local")
}

// TestScanOptions_Run_TargetPolicyMismatch verifies that specifying a target
// and a policy the target doesn't reference produces a mismatch error.
func TestScanOptions_Run_TargetPolicyMismatch(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	o := &scanOptions{
		Common:   &Common{},
		target:   "staging",
		policyID: "cis",
		timeout:  5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not reference policy")
	assert.Contains(t, err.Error(), "nist")
}

// TestScanOptions_Run_TargetMultiplePoliciesNoPolicyID verifies that a target
// with multiple policies and no --policy-id produces an error listing policies.
func TestScanOptions_Run_TargetMultiplePoliciesNoPolicyID(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	o := &scanOptions{
		Common:  &Common{},
		target:  "prod",
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "multiple policies")
	assert.Contains(t, err.Error(), "nist")
	assert.Contains(t, err.Error(), "cis")
}

// TestScanOptions_Run_NoArgsNoPolicyID verifies that running scan with neither
// a target nor --policy-id produces a clear error.
func TestScanOptions_Run_NoArgsNoPolicyID(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &scanOptions{
		Common:  &Common{},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "specify a target or --policy-id")
}

// TestScanOptions_Run_TargetSinglePolicyInferred verifies that a target with
// exactly one policy infers the policy ID (proceeds past resolution to
// policy lookup, which fails because the cache is empty — that's expected).
func TestScanOptions_Run_TargetSinglePolicyInferred(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	o := &scanOptions{
		Common:   &Common{},
		target:   "staging",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	// The resolution succeeds (infers "nist") but the scan fails later
	// because the policy is not cached. We verify it gets past resolution.
	err := o.run(context.Background())
	require.Error(t, err)
	// Should NOT contain resolution errors — it should fail at a later stage.
	assert.NotContains(t, err.Error(), "specify a target or --policy-id")
	assert.NotContains(t, err.Error(), "multiple policies")
	assert.NotContains(t, err.Error(), "not found in complytime.yaml")
	// Should fail at cache lookup — confirms resolution succeeded.
	assert.Contains(t, err.Error(), "not in cache")
}

// TestScanOptions_Run_PolicyIDOnlyBackwardCompat verifies that the existing
// --policy-id-only flow still works (backward compatibility).
func TestScanOptions_Run_PolicyIDOnlyBackwardCompat(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &scanOptions{
		Common:   &Common{},
		policyID: "test-policy",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	// Resolution succeeds, scan fails later at cache lookup — expected.
	err := o.run(context.Background())
	require.Error(t, err)
	// Should NOT contain resolution errors.
	assert.NotContains(t, err.Error(), "specify a target or --policy-id")
	assert.NotContains(t, err.Error(), "not found in complytime.yaml")
	// Should fail at cache lookup — confirms resolution succeeded.
	assert.Contains(t, err.Error(), "not in cache")
}

// TestScanOptions_Run_TargetWithPolicyID verifies that specifying both a valid
// target and a matching policy-id proceeds past resolution.
func TestScanOptions_Run_TargetWithPolicyID(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	o := &scanOptions{
		Common:   &Common{},
		target:   "prod",
		policyID: "nist",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	// Should NOT contain resolution errors.
	assert.NotContains(t, err.Error(), "specify a target or --policy-id")
	assert.NotContains(t, err.Error(), "does not reference policy")
	assert.NotContains(t, err.Error(), "not found in complytime.yaml")
	// Should fail at cache lookup — confirms resolution succeeded.
	assert.Contains(t, err.Error(), "not in cache")
}

func TestFilterTargetByID_Found(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "prod", Policies: []string{"nist"}},
		{ID: "staging", Policies: []string{"nist"}},
	}
	result := filterTargetByID(targets, "prod")
	require.Len(t, result, 1)
	assert.Equal(t, "prod", result[0].ID)
}

func TestFilterTargetByID_NotFound(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "prod", Policies: []string{"nist"}},
		{ID: "staging", Policies: []string{"cis"}},
	}
	result := filterTargetByID(targets, "nonexistent")
	require.Len(t, result, 2, "returns original slice when ID not found")
	assert.Equal(t, "prod", result[0].ID)
	assert.Equal(t, "staging", result[1].ID)
}

func TestCompleteTargetIDs_NoConfig(t *testing.T) {
	chdirTemp(t)
	ids, directive := completeTargetIDs(nil, nil, "")
	assert.Nil(t, ids)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

func TestCompleteTargetIDs_WithConfig(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	ids, directive := completeTargetIDs(nil, nil, "")
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	assert.Contains(t, ids, "prod")
	assert.Contains(t, ids, "staging")
}

func TestCompleteTargetIDs_AlreadyHasArg(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyConfig)
	ids, directive := completeTargetIDs(nil, []string{"prod"}, "")
	assert.Nil(t, ids, "should not complete when arg already provided")
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

// --- generateOptions tests ---

func TestGenerateOptions_Run_NoWorkspace(t *testing.T) {
	chdirTemp(t)
	o := &generateOptions{
		Common:  &Common{},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to load workspace config")
}

func TestGenerateOptions_Run_PolicyNotFound(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &generateOptions{
		Common:   &Common{},
		policyID: "nonexistent",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in config")
}

// --- providersOptions tests (complete) ---

// TestProvidersOptions_Complete verifies that complete() populates cacheDir
// and providerDir from the user's home directory.
func TestProvidersOptions_Complete(t *testing.T) {
	o := &providersOptions{Common: &Common{}}
	err := o.complete()
	require.NoError(t, err)
	assert.NotEmpty(t, o.providerDir, "providerDir should be populated")
	assert.NotEmpty(t, o.cacheDir, "cacheDir should be populated")
}

// TestProvidersOptions_Complete_CacheDirPreset verifies that complete() does
// not overwrite cacheDir when it is already set.
func TestProvidersOptions_Complete_CacheDirPreset(t *testing.T) {
	preset := t.TempDir()
	o := &providersOptions{Common: &Common{}, cacheDir: preset}
	err := o.complete()
	require.NoError(t, err)
	assert.Equal(t, preset, o.cacheDir, "cacheDir should not be overwritten when preset")
	assert.NotEmpty(t, o.providerDir, "providerDir should be populated")
}

// --- generateForAllTargets tests ---

// TestGenerateForAllTargets_EmptyGroups verifies that generateForAllTargets
// returns nil when no evaluator groups are provided.
func TestGenerateForAllTargets_EmptyGroups(t *testing.T) {
	cacheDir := t.TempDir()
	groups := map[string]policy.EvaluatorGroup{}
	targets := []complytime.TargetConfig{{ID: "local"}}
	available, err := generateForAllTargets(context.Background(), cacheDir, cacheDir, nil, groups, targets, nil)
	assert.NoError(t, err)
	assert.Empty(t, available)
}

// TestGenerateForAllTargets_CorruptState verifies that generateForAllTargets
// degrades gracefully when state.json is corrupt. It should warn to stderr
// and fall back to directory-scan mode (nil state) rather than returning a
// hard error.
func TestGenerateForAllTargets_CorruptState(t *testing.T) {
	cacheDir := t.TempDir()

	// Write corrupt state.json.
	statePath := filepath.Join(cacheDir, complytime.StateFileName)
	require.NoError(t, os.WriteFile(statePath, []byte("not valid json"), 0600))

	// Capture stderr to verify warning.
	origStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = origStderr })

	groups := map[string]policy.EvaluatorGroup{}
	targets := []complytime.TargetConfig{{ID: "local"}}
	available, err := generateForAllTargets(
		context.Background(), cacheDir, cacheDir, nil, groups, targets, nil,
	)

	w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)

	assert.NoError(t, err, "should not return error on corrupt state")
	assert.Empty(t, available)
	assert.Contains(t, buf.String(), "WARNING: failed to load cache state",
		"should warn to stderr about corrupt state")
}

// --- getOptions tests ---

func TestGetOptions_Run_NoWorkspace(t *testing.T) {
	chdirTemp(t)
	o := &getOptions{
		Common:   &Common{},
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to load workspace config")
}

// TestGetOptions_Run_WithComplypacks verifies that run() exercises the
// syncComplypacks code path when complypacks are configured. The sync
// itself fails (no registry) but the code path through run() is covered.
func TestGetOptions_Run_WithComplypacks(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, `policies:
  - url: registry.example.com/policies/test-policy:v1.0
    id: test-policy
complypacks:
  - url: registry.example.com/packs/test-pack:v1.0
    id: test-pack
targets:
  - id: local
    policies:
      - test-policy
`)
	o := &getOptions{
		Common:   &Common{},
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	// The run will fail during policy sync (no registry), but the code
	// path through run() including the syncComplypacks call is exercised.
	err := o.run(context.Background())
	require.Error(t, err)
	// Verify it fails on sync, not on config loading or complypacks parsing.
	assert.Contains(t, err.Error(), "registry")
}

// --- listOptions tests ---

func TestListOptions_Run_NoWorkspace(t *testing.T) {
	chdirTemp(t)
	tmpDir := t.TempDir()
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &bytes.Buffer{}}},
		cacheDir: tmpDir,
		dataDir:  tmpDir,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to load workspace config")
}

func TestListOptions_Run_ValidWorkspace(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	tmpDir := t.TempDir()
	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: tmpDir,
		dataDir:  tmpDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "POLICY ID")
}

func TestListOptions_Run_ShowsDigestColumn(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	// Seed cache state with a policy entry matching the config's repository.
	// ParsePolicyRef extracts "policies/test-policy" as the repository from
	// "registry.example.com/policies/test-policy:v1.0".
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version: "v1.0",
				Digest:  cachetest.DigestA,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "DIGEST")
	assert.Contains(t, output, "sha256:9f86d081884c")
}

func TestListOptions_Run_UncachedPolicyShowsDash(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	// No state seeded — policy is not cached.

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "DIGEST")
	// Should show "-" for digest when uncached. Version, evaluator,
	// controls, and digest columns all show "-".
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 2, "should have header + at least one data row")
	dataRow := lines[1]
	// Count occurrences of "-" in the data row
	// (version, evaluator, controls, digest = 4 minimum)
	dashCount := strings.Count(dataRow, "-")
	assert.GreaterOrEqual(t, dashCount, 4,
		"uncached policy should show '-' for version, evaluator, controls, and digest")
}

func TestListOptions_Run_ColumnOrder(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version:         "v1.0",
				Digest:          cachetest.DigestA,
				PolicyEvaluator: "openscap",
				ControlCount:    42,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 1, "should have header row")
	header := lines[0]

	// Verify column order: POLICY ID, VERSION, EVALUATOR, CONTROLS,
	// DIGEST, VERIFIED per spec requirement.
	versionIdx := strings.Index(header, "VERSION")
	evaluatorIdx := strings.Index(header, "EVALUATOR")
	controlsIdx := strings.Index(header, "CONTROLS")
	digestIdx := strings.Index(header, "DIGEST")
	assert.Greater(t, evaluatorIdx, versionIdx,
		"EVALUATOR must appear after VERSION")
	assert.Greater(t, controlsIdx, evaluatorIdx,
		"CONTROLS must appear after EVALUATOR")
	assert.Greater(t, digestIdx, controlsIdx,
		"DIGEST must appear after CONTROLS")
}

func TestListOptions_Run_ShowsMetadata(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version:         "v1.0",
				Digest:          cachetest.DigestA,
				PolicyEvaluator: "openscap",
				ControlCount:    42,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "EVALUATOR")
	assert.Contains(t, output, "CONTROLS")
	assert.Contains(t, output, "openscap")
	assert.Contains(t, output, "42")
}

func TestListOptions_Run_NoMetadataShowsDash(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	// Simulate pre-upgrade cache: policy state exists but no metadata
	// fields are populated (all zero values).
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version: "v1.0",
				Digest:  cachetest.DigestA,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "EVALUATOR")
	assert.Contains(t, output, "CONTROLS")
	// Data row should show "-" for evaluator and controls since
	// no metadata fields are populated.
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	dataRow := lines[1]
	// The data row should NOT contain "openscap" or numeric controls.
	assert.NotContains(t, dataRow, "openscap")
}

// multiPolicyListConfig has two policies for list --policy-id filter tests.
const multiPolicyListConfig = `policies:
  - url: registry.example.com/policies/nist-policy:v1.0
    id: nist-policy
  - url: registry.example.com/policies/cis-policy:v2.0
    id: cis-policy
targets:
  - id: local
    policies:
      - nist-policy
    variables:
      profile: test
`

func TestListOptions_Run_PolicyIDFilter(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, multiPolicyListConfig)

	cacheDir := t.TempDir()
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/nist-policy": {
				Version:         "v1.0",
				Digest:          "sha256:aaa111222333444555666777888999000aaabbbcccdddeeefff0001112223334",
				PolicyEvaluator: "openscap",
				ControlCount:    100,
			},
			"policies/cis-policy": {
				Version:         "v2.0",
				Digest:          "sha256:bbb444555666777888999000aaabbbcccdddeeefff0001112223344556677889",
				PolicyEvaluator: "opa",
				ControlCount:    50,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
		policyID: "cis-policy",
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	// Only cis-policy should appear.
	assert.Contains(t, output, "cis-policy")
	assert.Contains(t, output, "opa")
	assert.Contains(t, output, "50")
	// nist-policy should NOT appear.
	assert.NotContains(t, output, "nist-policy")
	assert.NotContains(t, output, "openscap")
}

func TestListOptions_Run_MultiEvaluatorShowsDash(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	// Multi-evaluator policy: PolicyEvaluator is empty but
	// ControlCount is populated (metadata exists).
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version:      "v1.0",
				Digest:       cachetest.DigestA,
				PolicyTitle:  "Multi-Eval Policy",
				ControlCount: 25,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	// Controls should show "25" since metadata exists.
	assert.Contains(t, output, "25")
	// The data row should show "-" for evaluator (multi-evaluator).
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	dataRow := lines[1]
	// Parse the EVALUATOR column position from the header and
	// verify the data row has "-" in that position.
	header := lines[0]
	evalIdx := strings.Index(header, "EVALUATOR")
	require.GreaterOrEqual(t, evalIdx, 0,
		"header must contain EVALUATOR column")
	ctrlIdx := strings.Index(header, "CONTROLS")
	require.Greater(t, ctrlIdx, evalIdx)
	evalField := strings.TrimSpace(
		dataRow[evalIdx:ctrlIdx])
	assert.Equal(t, "-", evalField,
		"multi-evaluator policy should show '-' for evaluator")
}

func TestListOptions_Run_ZeroControlsWithMetadata(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)

	cacheDir := t.TempDir()
	// Valid metadata with zero controls — should show "0", not "-".
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"policies/test-policy": {
				Version:         "v1.0",
				Digest:          cachetest.DigestA,
				PolicyEvaluator: "opa",
				ControlCount:    0,
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Output: Output{Out: &buf}},
		cacheDir: cacheDir,
		dataDir:  cacheDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "opa")
	// Should show "0" for controls, not "-", because metadata exists
	// (PolicyEvaluator is non-empty).
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	dataRow := lines[1]
	assert.Contains(t, dataRow, "0")
}

func TestPolicyMetadataFields_NoPolicyState(t *testing.T) {
	state := &cache.State{
		Policies: make(map[string]cache.PolicyState),
	}
	eval, ctrl := policyMetadataFields(state, "nonexistent")
	assert.Equal(t, "-", eval)
	assert.Equal(t, "-", ctrl)
}

func TestPolicyMetadataFields_NoMetadata(t *testing.T) {
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"repo": {Version: "v1.0", Digest: "sha256:abc123def4567890123456789012345678901234567890123456789012340000"},
		},
	}
	eval, ctrl := policyMetadataFields(state, "repo")
	assert.Equal(t, "-", eval)
	assert.Equal(t, "-", ctrl)
}

func TestPolicyMetadataFields_WithEvaluator(t *testing.T) {
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"repo": {
				Version:         "v1.0",
				PolicyEvaluator: "openscap",
				ControlCount:    42,
			},
		},
	}
	eval, ctrl := policyMetadataFields(state, "repo")
	assert.Equal(t, "openscap", eval)
	assert.Equal(t, "42", ctrl)
}

func TestPolicyMetadataFields_MultiEvaluator(t *testing.T) {
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"repo": {
				Version:      "v1.0",
				PolicyTitle:  "Multi-Eval",
				ControlCount: 10,
			},
		},
	}
	eval, ctrl := policyMetadataFields(state, "repo")
	assert.Equal(t, "-", eval)
	assert.Equal(t, "10", ctrl)
}

func TestPolicyMetadataFields_ZeroControlsWithEvaluator(t *testing.T) {
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"repo": {
				Version:         "v1.0",
				PolicyEvaluator: "opa",
				ControlCount:    0,
			},
		},
	}
	eval, ctrl := policyMetadataFields(state, "repo")
	assert.Equal(t, "opa", eval)
	assert.Equal(t, "0", ctrl)
}

func TestHasMetadata_AllZero(t *testing.T) {
	ps := cache.PolicyState{Version: "v1.0", Digest: "sha256:abc123def4567890123456789012345678901234567890123456789012340000"}
	assert.False(t, hasMetadata(ps))
}

func TestHasMetadata_TitleOnly(t *testing.T) {
	ps := cache.PolicyState{PolicyTitle: "My Policy"}
	assert.True(t, hasMetadata(ps))
}

func TestHasMetadata_EvaluatorOnly(t *testing.T) {
	ps := cache.PolicyState{PolicyEvaluator: "opa"}
	assert.True(t, hasMetadata(ps))
}

func TestHasMetadata_ControlCountOnly(t *testing.T) {
	ps := cache.PolicyState{ControlCount: 5}
	assert.True(t, hasMetadata(ps))
}

func TestHasMetadata_AssessmentCountOnly(t *testing.T) {
	ps := cache.PolicyState{AssessmentCount: 3}
	assert.True(t, hasMetadata(ps))
}

func TestAbbreviateDigest(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect string
	}{
		{"full sha256", cachetest.DigestA, "sha256:9f86d081884c"},
		{"full sha256 alt", cachetest.DigestB, "sha256:3e23e8160039"},
		{"empty", "", "-"},
		{"no colon", "invaliddigest", "invaliddigest"},
		{"sha512 full", "sha512:cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e", "sha512:cf83e1357eef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expect, abbreviateDigest(tt.input))
		})
	}
}

// --- initOptions tests ---

func TestInitOptions_Run_AlreadyExists(t *testing.T) {
	chdirTemp(t)
	writeWorkspaceConfig(t, minimalConfig)
	o := &initOptions{Common: &Common{}}
	err := o.run()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

// --- providersOptions tests ---

func TestProvidersOptions_Run_EmptyProviderDir(t *testing.T) {
	// Keep providers installed on the host out of discovery.
	t.Setenv(complytime.SystemProviderDirEnvVar, t.TempDir())
	tmpDir := t.TempDir()
	o := &providersOptions{
		Common:      &Common{},
		providerDir: t.TempDir(),
		cacheDir:    tmpDir,
		dataDir:     tmpDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)
}

// TestProviders_WithComplypack verifies that the providers table shows the
// cached complypack version when a complypack is stored for a provider's
// evaluator-id.
func TestProviders_WithComplypack(t *testing.T) {
	cacheDir := t.TempDir()
	cc := cache.NewComplypackCache(cacheDir, nil)

	// Store a complypack for the evaluator-id.
	cfg := complypack.Config{
		ID:          "io.complytime.opa-controls",
		EvaluatorID: "io.complytime.opa",
		Version:     "1.2.3",
	}
	_, err := cc.Store(cfg, strings.NewReader("test content"))
	require.NoError(t, err)

	// Verify lookupComplypackVersion returns the stored version.
	version := lookupComplypackVersion(cc, "io.complytime.opa")
	assert.Equal(t, "1.2.3", version)

	// Verify the version appears in a rendered table row.
	// Build a row manually (simulating what buildProviderRows produces)
	// and render it through ShowPlainTable to confirm the COMPLYPACK column.
	headers := []string{"PROVIDER ID", "PATH", "STATUS", "VERSION", "COMPLYPACK"}
	rows := [][]string{
		{"io.complytime.opa", "complyctl-provider-opa", "healthy", "0.1.0", version},
	}
	var buf bytes.Buffer
	terminal.ShowPlainTable(&buf, headers, rows)
	output := buf.String()
	assert.Contains(t, output, "COMPLYPACK")
	assert.Contains(t, output, "1.2.3")
}

// TestProviders_WithoutComplypack verifies that the providers table shows
// "none" in the COMPLYPACK column when no complypack is cached for a
// provider's evaluator-id.
func TestProviders_WithoutComplypack(t *testing.T) {
	cacheDir := t.TempDir()
	cc := cache.NewComplypackCache(cacheDir, nil)

	// No complypack stored — lookupComplypackVersion should return "none".
	version := lookupComplypackVersion(cc, "io.complytime.opa")
	assert.Equal(t, "none", version)

	// Verify "none" appears in a rendered table row.
	headers := []string{"PROVIDER ID", "PATH", "STATUS", "VERSION", "COMPLYPACK"}
	rows := [][]string{
		{"io.complytime.opa", "complyctl-provider-opa", "healthy", "0.1.0", version},
	}
	var buf bytes.Buffer
	terminal.ShowPlainTable(&buf, headers, rows)
	output := buf.String()
	assert.Contains(t, output, "COMPLYPACK")
	assert.Contains(t, output, "none")
}

// --- helper tests ---

func TestFilterTargetsForPolicy(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "t1", Policies: []string{"p1", "p2"}},
		{ID: "t2", Policies: []string{"p2"}},
		{ID: "t3", Policies: []string{"p3"}},
	}
	result := filterTargetsForPolicy(targets, "p2")
	require.Len(t, result, 2)
	assert.Equal(t, "t1", result[0].ID)
	assert.Equal(t, "t2", result[1].ID)
}

// --- checkOperationalErrors tests ---

func TestCheckOperationalErrors_NoErrors(t *testing.T) {
	assert.NoError(t, checkOperationalErrors(nil))
	assert.NoError(t, checkOperationalErrors([]string{}))
}

func TestCheckOperationalErrors_SingleError(t *testing.T) {
	err := checkOperationalErrors([]string{"target 'staging': clone failed"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "1 operational error —")
	assert.NotContains(t, err.Error(), "1 operational errors")
	assert.Contains(t, err.Error(), "some targets could not be evaluated")
}

func TestCheckOperationalErrors_MultipleErrors(t *testing.T) {
	err := checkOperationalErrors([]string{
		"target 'staging': clone failed",
		"target 'dev': missing tool",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "2 operational errors")
}

// --- reportOperationalWarnings tests ---

func TestReportOperationalWarnings_NoErrors(t *testing.T) {
	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })

	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	reportOperationalWarnings(nil)

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)

	assert.Empty(t, buf.String())
}

func TestReportOperationalWarnings_WithErrors(t *testing.T) {
	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })

	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	reportOperationalWarnings([]string{"target 'staging': clone failed"})

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)

	assert.Contains(t, buf.String(), "WARNING: 1 operational error during scan")
	assert.Contains(t, buf.String(), "clone failed")
}

// --- processScanOutput tests ---

func testRequirementDefinitions(requirements map[string]string) *policy.DefinitionContext {
	context := &policy.DefinitionContext{
		Requirements: make(map[string]policy.RequirementDefinition),
		Plans:        make(map[string]policy.PlanDefinition),
	}
	for requirement, control := range requirements {
		context.Requirements[requirement] = policy.RequirementDefinition{
			ControlID: control,
			Document:  policy.DefinitionDocument{ID: "test-catalog", Title: "Test catalog"},
		}
	}
	return context
}

func TestProcessScanOutput_NoErrors_ReturnsNil(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(tmpDir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	scanOut := &scanOutput{
		assessments: []provider.AssessmentLog{{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
		}},
		assessmentTargets: []string{"target-1"},
		errors:            nil,
	}
	policyTargets := []complytime.TargetConfig{{ID: "target-1"}}
	mappings := &resolvedMappings{
		definitions:  testRequirementDefinitions(map[string]string{"req-1": "ctrl-1"}),
		reqToControl: map[string]string{"req-1": "ctrl-1"},
	}

	err = processScanOutput(nil, "yaml", scanOut, "test-repo", mappings, nil, policyTargets, "test-policy", []string{"target-1"}, tmpDir, true)
	assert.NoError(t, err)
}

func TestProcessScanOutput_WithErrors_ReturnsError(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(tmpDir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	// Suppress warnings to stderr during test.
	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	_, w, pipeErr := os.Pipe()
	require.NoError(t, pipeErr)
	os.Stderr = w

	scanOut := &scanOutput{
		assessments: []provider.AssessmentLog{{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
		}},
		assessmentTargets: []string{"target-1"},
		errors:            []string{"target 'staging': clone failed"},
	}
	policyTargets := []complytime.TargetConfig{{ID: "target-1"}}
	mappings := &resolvedMappings{
		definitions:  testRequirementDefinitions(map[string]string{"req-1": "ctrl-1"}),
		reqToControl: map[string]string{"req-1": "ctrl-1"},
	}

	err = processScanOutput(nil, "yaml", scanOut, "test-repo", mappings, nil, policyTargets, "test-policy", []string{"target-1"}, tmpDir, true)
	w.Close()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "1 operational error")
}

// --- writeFormatReports tests ---

func TestWriteFormatReports_AllSucceed_NoWarnings(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "req-1",
		Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}})
	logPath := filepath.Join(tmpDir, "eval.yaml")
	require.NoError(t, os.WriteFile(logPath, []byte("test"), 0600))

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports([]string{
		complytime.OutputFormatOSCAL,
		complytime.OutputFormatSARIF,
	}, eval, logPath, tmpDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	assert.Empty(t, buf.String(), "no warnings expected when all formatters succeed")
}

func TestWriteFormatReports_FailuresContinuePastFirstError(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "req-1",
		Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}})
	logPath := filepath.Join(tmpDir, "eval.yaml")
	require.NoError(t, os.WriteFile(logPath, []byte("test"), 0600))

	// Create a file where a directory is expected, blocking MkdirAll.
	// All formatters share the same outDir so all fail, but the function
	// must continue past each failure and collect all warnings.
	badDir := filepath.Join(tmpDir, "blocked")
	require.NoError(t, os.WriteFile(badDir, []byte("blocker"), 0600))
	blockedOutDir := filepath.Join(badDir, "subdir")

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports([]string{
		complytime.OutputFormatSARIF,
		complytime.OutputFormatOSCAL,
	}, eval, logPath, blockedOutDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	stderr := buf.String()
	assert.Contains(t, stderr, "warning: sarif formatter failed:",
		"SARIF warning should be emitted")
	assert.Contains(t, stderr, "warning: oscal formatter failed:",
		"OSCAL warning should be emitted — function must continue past first failure")
}

func TestWriteFormatReports_MixedSuccess_OneFailsOtherSucceeds(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "req-1",
		Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}})
	logPath := filepath.Join(tmpDir, "eval.yaml")
	require.NoError(t, os.WriteFile(logPath, []byte("test"), 0600))

	// Inject a SARIF failure while leaving OSCAL intact.
	origSARIF := writeSARIFReport
	t.Cleanup(func() { writeSARIFReport = origSARIF })
	writeSARIFReport = func(_ *output.Evaluator, _ string) (string, error) {
		return "", errors.New("simulated sarif failure")
	}

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports([]string{
		complytime.OutputFormatSARIF,
		complytime.OutputFormatOSCAL,
	}, eval, logPath, tmpDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	stderr := buf.String()

	assert.Contains(t, stderr, "warning: sarif formatter failed:",
		"SARIF warning should be emitted for the injected failure")

	// The OSCAL formatter must succeed and produce its report file.
	matches, globErr := filepath.Glob(
		filepath.Join(tmpDir, "assessment-results-*.json"))
	require.NoError(t, globErr)
	assert.Len(t, matches, 1,
		"OSCAL report file should exist after SARIF failure")
}

func TestWriteFormatReports_AllFail_AllWarningsEmitted(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "req-1",
		Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}})
	logPath := filepath.Join(tmpDir, "eval.yaml")
	require.NoError(t, os.WriteFile(logPath, []byte("test"), 0600))

	// Create a file where the output directory would be, blocking MkdirAll.
	badDir := filepath.Join(tmpDir, "blocked")
	require.NoError(t, os.WriteFile(badDir, []byte("blocker"), 0600))
	blockedOutDir := filepath.Join(badDir, "subdir")

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports([]string{
		complytime.OutputFormatOSCAL,
		complytime.OutputFormatPretty,
		complytime.OutputFormatSARIF,
	}, eval, logPath, blockedOutDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	stderr := buf.String()
	assert.Contains(t, stderr, "warning: oscal formatter failed:")
	assert.Contains(t, stderr, "warning: pretty formatter failed:")
	assert.Contains(t, stderr, "warning: sarif formatter failed:")
}

func TestWriteFormatReports_UnsupportedFormatWarning(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "req-1",
		Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}})
	logPath := filepath.Join(tmpDir, "eval.yaml")
	require.NoError(t, os.WriteFile(logPath, []byte("test"), 0600))

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports([]string{"unknown-format"}, eval, logPath, tmpDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	assert.Contains(t, buf.String(), `unsupported format "unknown-format" (skipped)`,
		"unsupported format should emit a warning")
}

func TestWriteFormatReports_EmptyFormats_NoOp(t *testing.T) {
	tmpDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)

	oldStderr := os.Stderr
	t.Cleanup(func() { os.Stderr = oldStderr })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w

	writeFormatReports(nil, eval, "", tmpDir, "test-repo")

	w.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	assert.Empty(t, buf.String(), "nil formats should produce no output")
}

// --- buildEvaluators tests ---

func TestBuildEvaluators_PerTargetIsolation(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyRefs := []gemara.MappingReference{
		{Id: "pol-1", Title: "Policy One"},
	}
	perTargetRefs := map[string][]provider.MappingReference{
		"target-a": {
			{ID: "prov-a", Title: "Provider A"},
		},
		"target-b": {
			{ID: "prov-b", Title: "Provider B"},
		},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "target-a"},
		{ID: "target-b"},
	}

	evaluators, collisions, discarded, err := buildEvaluators(
		"test-repo", mappings, policyRefs,
		perTargetRefs, policyTargets, nil, nil, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 2)
	require.Empty(t, collisions)
	require.Empty(t, discarded)

	// target-a evaluator has pol-1 + prov-a only
	refsA := evaluators[0].GemaraLog().Metadata.MappingReferences
	require.Len(t, refsA, 2)
	assert.Equal(t, "pol-1", refsA[0].Id)
	assert.Equal(t, "prov-a", refsA[1].Id)

	// target-b evaluator has pol-1 + prov-b only
	refsB := evaluators[1].GemaraLog().Metadata.MappingReferences
	require.Len(t, refsB, 2)
	assert.Equal(t, "pol-1", refsB[0].Id)
	assert.Equal(t, "prov-b", refsB[1].Id)
}

func TestBuildEvaluators_PropagatesTargetName(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "soar-123", Name: "APP-001"},
		{ID: "host-1"},
	}

	evaluators, collisions, discarded, err := buildEvaluators(
		"test-repo", mappings, nil, nil, policyTargets, nil, nil, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 2)
	require.Empty(t, collisions)
	require.Empty(t, discarded)

	assert.Equal(t, "soar-123", evaluators[0].TargetID())
	assert.Equal(t, "APP-001", evaluators[0].TargetName())
	logA := evaluators[0].GemaraLog()
	assert.Equal(t, "soar-123", logA.Target.Id)
	assert.Equal(t, "APP-001", logA.Target.Name)

	assert.Equal(t, "host-1", evaluators[1].TargetID())
	assert.Equal(t, "host-1", evaluators[1].TargetName())
	logB := evaluators[1].GemaraLog()
	assert.Equal(t, "host-1", logB.Target.Id)
	assert.Equal(t, "host-1", logB.Target.Name)
}

func TestBuildEvaluators_PreservesPaddedIDFallbackVerbatim(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: " host-1 "},
		{ID: " host-2 ", Name: ""},
		{ID: " host-3 ", Name: "   "},
		{ID: " host-4 ", Name: "\t\n "},
	}

	evaluators, collisions, discarded, err := buildEvaluators(
		"test-repo", mappings, nil, nil, policyTargets, nil, nil, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 4)
	require.Empty(t, collisions)
	require.Empty(t, discarded)

	wantIDs := []string{" host-1 ", " host-2 ", " host-3 ", " host-4 "}
	for i, want := range wantIDs {
		assert.Equal(t, want, evaluators[i].TargetID())
		assert.Equal(t, want, evaluators[i].TargetName())
		log := evaluators[i].GemaraLog()
		assert.Equal(t, want, log.Target.Id)
		assert.Equal(t, want, log.Target.Name)
	}
}

func TestBuildEvaluators_TrimsExplicitTargetName(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: " host-1 ", Name: "  APP-001  "},
		{ID: " host-2 ", Name: " host-2 "},
	}

	evaluators, _, _, err := buildEvaluators(
		"test-repo", mappings, nil, nil, policyTargets, nil, nil, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 2)

	assert.Equal(t, " host-1 ", evaluators[0].TargetID())
	assert.Equal(t, "APP-001", evaluators[0].TargetName())
	assert.Equal(t, "APP-001", evaluators[0].GemaraLog().Target.Name)

	assert.Equal(t, " host-2 ", evaluators[1].TargetID())
	assert.Equal(t, "host-2", evaluators[1].TargetName())
	assert.Equal(t, "host-2", evaluators[1].GemaraLog().Target.Name)
}

func TestProviderTarget_HasNoNameField(t *testing.T) {
	typ := reflect.TypeOf(provider.Target{})
	fields := make([]string, 0, typ.NumField())
	for i := 0; i < typ.NumField(); i++ {
		fields = append(fields, typ.Field(i).Name)
	}
	assert.Equal(t, []string{"TargetID", "Variables"}, fields)
}

func TestBuildEvaluators_DuplicateNamesRemainDistinct(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "soar-1", Name: "APP-001", Policies: []string{"nist"}},
		{ID: "soar-2", Name: "APP-001", Policies: []string{"nist"}},
	}
	evaluators, _, _, err := buildEvaluators("test-repo", mappings, nil, nil, policyTargets, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, evaluators, 2)
	assert.Equal(t, "soar-1", evaluators[0].TargetID())
	assert.Equal(t, "soar-2", evaluators[1].TargetID())
	assert.Equal(t, "APP-001", evaluators[0].TargetName())
	assert.Equal(t, "APP-001", evaluators[1].TargetName())
}

func TestBuildEvaluators_CollisionDedup(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	// Policy and provider share the same ID — collision
	policyRefs := []gemara.MappingReference{
		{Id: "shared-id", Title: "Policy Version"},
	}
	perTargetRefs := map[string][]provider.MappingReference{
		"target-a": {
			{ID: "shared-id", Title: "Provider Version"},
		},
		"target-b": {
			{ID: "shared-id", Title: "Provider Version"},
		},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "target-a"},
		{ID: "target-b"},
	}

	_, collisions, _, err := buildEvaluators(
		"test-repo", mappings, policyRefs,
		perTargetRefs, policyTargets, nil, nil, nil,
	)

	// Same collision on both targets should be reported once
	require.NoError(t, err)
	require.Len(t, collisions, 1)
	assert.Equal(t, "shared-id", collisions[0].ID)
	assert.True(t, collisions[0].PolicyWins)
}

func TestBuildEvaluators_IdenticalProviderRefsAcrossTargets(
	t *testing.T,
) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	// Same provider ref returned for both targets — no collision
	perTargetRefs := map[string][]provider.MappingReference{
		"target-a": {
			{ID: "test-source", Title: "Test Source"},
		},
		"target-b": {
			{ID: "test-source", Title: "Test Source"},
		},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "target-a"},
		{ID: "target-b"},
	}

	evaluators, collisions, _, err := buildEvaluators(
		"test-repo", mappings, nil,
		perTargetRefs, policyTargets, nil, nil, nil,
	)

	// No collisions — each target merges independently
	require.NoError(t, err)
	require.Empty(t, collisions)
	require.Len(t, evaluators, 2)

	// Both evaluators have the ref
	refsA := evaluators[0].GemaraLog().Metadata.MappingReferences
	require.Len(t, refsA, 1)
	assert.Equal(t, "test-source", refsA[0].Id)

	refsB := evaluators[1].GemaraLog().Metadata.MappingReferences
	require.Len(t, refsB, 1)
	assert.Equal(t, "test-source", refsB[0].Id)
}

func TestBuildEvaluators_EmptyPerTargetRefs(t *testing.T) {
	mappings := &resolvedMappings{
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	policyRefs := []gemara.MappingReference{
		{Id: "pol-1", Title: "Policy One"},
	}
	policyTargets := []complytime.TargetConfig{
		{ID: "target-a"},
	}

	evaluators, collisions, discarded, err := buildEvaluators(
		"test-repo", mappings, policyRefs,
		map[string][]provider.MappingReference{},
		policyTargets, nil, nil, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 1)
	require.Empty(t, collisions)
	require.Empty(t, discarded)

	// Only policy refs present
	refs := evaluators[0].GemaraLog().Metadata.MappingReferences
	require.Len(t, refs, 1)
	assert.Equal(t, "pol-1", refs[0].Id)
}

func TestBuildEvaluators_PerTargetAssessmentFiltering(
	t *testing.T,
) {
	mappings := &resolvedMappings{
		definitions: testRequirementDefinitions(map[string]string{
			"req-1": "req-1", "req-2": "req-2",
		}),
		reqToControl:       map[string]string{},
		reqToPlan:          map[string]string{},
		reqToComplypackRef: map[string]string{},
	}
	allAssessments := []provider.AssessmentLog{
		{RequirementID: "req-1", Steps: []provider.Step{
			{Name: "check", Result: provider.ResultPassed},
		}},
		{RequirementID: "req-2", Steps: []provider.Step{
			{Name: "check", Result: provider.ResultFailed},
		}},
	}
	assessmentTargets := []string{"target-a", "target-b"}
	policyTargets := []complytime.TargetConfig{
		{ID: "target-a"},
		{ID: "target-b"},
	}

	evaluators, _, _, err := buildEvaluators(
		"test-repo", mappings, nil,
		map[string][]provider.MappingReference{},
		policyTargets, allAssessments, assessmentTargets, nil,
	)

	require.NoError(t, err)
	require.Len(t, evaluators, 2)

	// target-a evaluator has only req-1 (passed)
	logA := evaluators[0].GemaraLog()
	require.Len(t, logA.Evaluations, 1)
	assert.Equal(t, gemara.Passed, logA.Result)

	// target-b evaluator has only req-2 (failed)
	logB := evaluators[1].GemaraLog()
	require.Len(t, logB.Evaluations, 1)
	assert.Equal(t, gemara.Failed, logB.Result)
}

// --- extractPlanToReqMap tests ---

func TestExtractPlanToReqMap_NilGraph(t *testing.T) {
	m := extractPlanToReqMap(nil)
	assert.Empty(t, m)
}

func TestExtractPlanToReqMap_WithAssessments(t *testing.T) {
	graph := &policy.DependencyGraph{
		Assessments: []policy.Assessment{
			{ID: "ap-1", RequirementID: "req-1"},
			{ID: "ap-2", RequirementID: "req-2"},
			{ID: "ap-3", RequirementID: ""}, // empty requirement — should be skipped
		},
	}
	m := extractPlanToReqMap(graph)
	assert.Equal(t, "req-1", m["ap-1"])
	assert.Equal(t, "req-2", m["ap-2"])
	_, exists := m["ap-3"]
	assert.False(t, exists, "empty RequirementID should not be mapped")
}

func TestExtractPlanToReqMap_EmptyAssessments(t *testing.T) {
	graph := &policy.DependencyGraph{
		Assessments: []policy.Assessment{},
	}
	m := extractPlanToReqMap(graph)
	assert.Empty(t, m)
}

// --- resolveAssessmentIDs tests ---

func TestResolveAssessmentIDs_RequirementMatchDoesNotInventPlan(t *testing.T) {
	for _, ambiguous := range []bool{false, true} {
		t.Run(map[bool]string{false: "unique", true: "ambiguous"}[ambiguous], func(t *testing.T) {
			plans := map[string]string{"plan-a": "shared"}
			if ambiguous {
				plans["plan-b"] = "shared"
			}
			// The gRPC client puts the wire requirement_id (a match ID) in PlanID.
			assessments := []provider.AssessmentLog{{PlanID: "shared"}}
			resolveAssessmentIDs(assessments, plans)
			assert.Empty(t, assessments[0].PlanID)
			assert.Equal(t, "shared", assessments[0].RequirementID)
			evaluator := output.NewLegacyEvaluator("policy", "target", "", nil, reverseMap(plans), nil, nil)
			evaluator.AddTarget(assessments)
			log := evaluator.GemaraLog().Evaluations[0].AssessmentLogs[0]
			if ambiguous {
				assert.Nil(t, log.Plan)
			} else {
				require.NotNil(t, log.Plan)
				assert.Equal(t, "plan-a", log.Plan.EntryId)
			}
		})
	}
}

func TestResolveAssessmentIDs_ReplacesMatchingIDs(t *testing.T) {
	assessments := []provider.AssessmentLog{
		{PlanID: "ap-1"},
		{RequirementID: "req-already-correct"},
	}
	planToReq := map[string]string{"ap-1": "req-1"}
	resolveAssessmentIDs(assessments, planToReq)
	assert.Equal(t, "ap-1", assessments[0].PlanID)
	assert.Equal(t, "req-1", assessments[0].RequirementID)
	assert.Equal(t, "req-already-correct", assessments[1].RequirementID)
}

func TestResolveAssessmentIDs_EmptyMap(t *testing.T) {
	assessments := []provider.AssessmentLog{{PlanID: "ap-1"}}
	resolveAssessmentIDs(assessments, map[string]string{})
	assert.Equal(t, "ap-1", assessments[0].RequirementID)
}

func TestResolveAssessmentIDs_NilAssessments(t *testing.T) {
	resolveAssessmentIDs(nil, map[string]string{"ap-1": "req-1"})
	// Should not panic
}

func TestResolveAssessmentIDs_AllReplaced(t *testing.T) {
	assessments := []provider.AssessmentLog{
		{PlanID: "ap-1"},
		{PlanID: "ap-2"},
	}
	planToReq := map[string]string{
		"ap-1": "req-1",
		"ap-2": "req-2",
	}
	resolveAssessmentIDs(assessments, planToReq)
	assert.Equal(t, "req-1", assessments[0].RequirementID)
	assert.Equal(t, "req-2", assessments[1].RequirementID)
}

func TestResolveAssessmentIDs_LogsWarningForUnresolved(t *testing.T) {
	saveLogger(t)

	var buf bytes.Buffer
	logger = log.NewLogger(&buf)
	logger.SetLevel(hclog.Warn)

	assessments := []provider.AssessmentLog{
		{PlanID: "unknown-plan-id"},
	}
	planToReq := map[string]string{"ap-1": "req-1"}
	resolveAssessmentIDs(assessments, planToReq)

	output := buf.String()
	assert.Contains(t, output, "unknown-plan-id")
	assert.Contains(t, output, "unresolved assessment ID")
	// Verify fallback still copies matchID to RequirementID
	assert.Equal(t, "unknown-plan-id", assessments[0].RequirementID)
}

func TestResolveAssessmentIDs_NoWarningWhenResolved(t *testing.T) {
	saveLogger(t)

	var buf bytes.Buffer
	logger = log.NewLogger(&buf)
	logger.SetLevel(hclog.Warn)

	assessments := []provider.AssessmentLog{
		{PlanID: "ap-1"},
	}
	planToReq := map[string]string{"ap-1": "req-1"}
	resolveAssessmentIDs(assessments, planToReq)

	output := buf.String()
	assert.NotContains(t, output, "unresolved")
}

func TestResolveAssessmentIDs_NoWarningWhenRequirementIDPresent(t *testing.T) {
	saveLogger(t)

	var buf bytes.Buffer
	logger = log.NewLogger(&buf)
	logger.SetLevel(hclog.Warn)

	// When RequirementID is already set, the else-if branch is skipped,
	// so no warning should fire even if PlanID is unresolvable.
	assessments := []provider.AssessmentLog{
		{PlanID: "unknown", RequirementID: "already-set"},
	}
	planToReq := map[string]string{"ap-1": "req-1"}
	resolveAssessmentIDs(assessments, planToReq)

	output := buf.String()
	assert.NotContains(t, output, "unresolved")
	assert.Equal(t, "already-set", assessments[0].RequirementID)
}

// --- extractReqToControlMap tests ---

func TestExtractReqToControlMap_NilGraph(t *testing.T) {
	m := extractReqToControlMap(nil)
	assert.Empty(t, m)
}

func TestExtractReqToControlMap_WithControls(t *testing.T) {
	graph := &policy.DependencyGraph{
		Controls: []policy.Control{
			{
				Parsed: &gemara.ControlCatalog{
					Controls: []gemara.Control{
						{
							Id: "ctrl-1",
							AssessmentRequirements: []gemara.AssessmentRequirement{
								{Id: "req-1"},
								{Id: "req-2"},
							},
						},
					},
				},
			},
		},
	}
	m := extractReqToControlMap(graph)
	assert.Equal(t, "ctrl-1", m["req-1"])
	assert.Equal(t, "ctrl-1", m["req-2"])
}

// --- evaluatorArtifactsExist tests ---

func TestEvaluatorArtifactsExist_EmptySlice(t *testing.T) {
	chdirTemp(t)
	assert.True(t, evaluatorArtifactsExist(".", nil), "nil evaluator list should return true")
	assert.True(t, evaluatorArtifactsExist(".", []string{}), "empty evaluator list should return true")
}

func TestEvaluatorArtifactsExist_DirExistsWithFiles(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "policy.rego"), []byte("package test"), 0600))

	assert.True(t, evaluatorArtifactsExist(baseDir, []string{"ampel"}))
}

func TestEvaluatorArtifactsExist_DirMissing(t *testing.T) {
	baseDir := t.TempDir()
	assert.False(t, evaluatorArtifactsExist(baseDir, []string{"ampel"}))
}

func TestEvaluatorArtifactsExist_DirExistsButEmpty(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.MkdirAll(evalDir, 0750))

	assert.False(t, evaluatorArtifactsExist(baseDir, []string{"ampel"}))
}

func TestEvaluatorArtifactsExist_MultipleEvaluators_AllPresent(t *testing.T) {
	baseDir := t.TempDir()
	for _, id := range []string{"ampel", "openscap"} {
		evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, id)
		require.NoError(t, os.MkdirAll(evalDir, 0750))
		require.NoError(t, os.WriteFile(filepath.Join(evalDir, "artifact.json"), []byte("{}"), 0600))
	}

	assert.True(t, evaluatorArtifactsExist(baseDir, []string{"ampel", "openscap"}))
}

func TestEvaluatorArtifactsExist_MultipleEvaluators_OneMissing(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "artifact.json"), []byte("{}"), 0600))

	assert.False(t, evaluatorArtifactsExist(baseDir, []string{"ampel", "openscap"}),
		"should return false when any evaluator directory is missing")
}

func TestEvaluatorArtifactsExist_PathIsFile(t *testing.T) {
	baseDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, complytime.WorkspaceDir), 0750))
	filePath := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.WriteFile(filePath, []byte("not a dir"), 0600))

	assert.False(t, evaluatorArtifactsExist(baseDir, []string{"ampel"}),
		"should return false when path is a file, not a directory")
}

// --- needsRegeneration tests ---

func TestNeedsRegeneration_NilState(t *testing.T) {
	assert.True(t, needsRegeneration(".", nil, cachetest.DigestA, nil, "test-policy"),
		"nil generation state should require regeneration")
}

func TestNeedsRegeneration_StaleDigest(t *testing.T) {
	state := policy.NewGenerationState("test-policy", cachetest.DigestC, cachetest.DigestA, []string{"ampel"}, nil)
	assert.True(t, needsRegeneration(".", state, cachetest.DigestB, nil, "test-policy"),
		"mismatched digest should require regeneration")
}

func TestNeedsRegeneration_FreshWithArtifacts(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "policy.rego"), []byte("package test"), 0600))

	state := policy.NewGenerationState("test-policy", cachetest.DigestC, cachetest.DigestA, []string{"ampel"}, nil)
	assert.False(t, needsRegeneration(baseDir, state, cachetest.DigestA, nil, "test-policy"),
		"fresh digest with existing artifacts should not require regeneration")
}

func TestNeedsRegeneration_UnknownEvaluatorOwnership(t *testing.T) {
	state := policy.NewGenerationState("test-policy", cachetest.DigestC, cachetest.DigestA, nil, nil)
	assert.True(t, needsRegeneration(t.TempDir(), state, cachetest.DigestA, nil, "test-policy"),
		"state without evaluator ownership must never be considered fresh")
}

func TestNeedsRegeneration_FreshButArtifactsMissing(t *testing.T) {
	baseDir := t.TempDir()
	// Do not create the evaluator directory — simulates deleted artifacts.
	state := policy.NewGenerationState("test-policy", cachetest.DigestC, cachetest.DigestA, []string{"ampel"}, nil)
	assert.True(t, needsRegeneration(baseDir, state, cachetest.DigestA, nil, "test-policy"),
		"fresh digest but missing artifacts should require regeneration")
}

func TestNeedsRegeneration_ComplypackDigestChanged(t *testing.T) {
	baseDir := t.TempDir()
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "ampel")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "policy.rego"), []byte("package test"), 0600))

	state := policy.NewGenerationState("test-policy", cachetest.DigestC, cachetest.DigestA, []string{"ampel"},
		map[string]string{"opa": cachetest.DigestB})
	assert.True(t, needsRegeneration(baseDir, state, cachetest.DigestA,
		map[string]string{"opa": cachetest.DigestC}, "test-policy"),
		"changed complypack digest should require regeneration")
}

func TestComplypackDigestsByEvaluator_Empty(t *testing.T) {
	state := &cache.State{
		Complypacks: make(map[string]cache.PolicyState),
	}
	result := complypackDigestsByEvaluator(state)
	assert.Empty(t, result)
}

func TestComplypackDigestsByEvaluator_SkipsIncomplete(t *testing.T) {
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"repo/missing-digest":    {EvaluatorID: "opa", Digest: ""},
			"repo/missing-evaluator": {EvaluatorID: "", Digest: cachetest.DigestA},
		},
	}
	result := complypackDigestsByEvaluator(state)
	assert.Empty(t, result)
}

func TestComplypackDigestsByEvaluator_ExtractsDigests(t *testing.T) {
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"example.com/cp/opa":   {EvaluatorID: "io.complytime.opa", Digest: cachetest.DigestA},
			"example.com/cp/ampel": {EvaluatorID: "io.complytime.ampel", Digest: cachetest.DigestB},
		},
	}
	result := complypackDigestsByEvaluator(state)
	assert.Equal(t, map[string]string{
		"io.complytime.opa":   cachetest.DigestA,
		"io.complytime.ampel": cachetest.DigestB,
	}, result)
}

// --- filterComplypackDigests tests ---

func TestFilterComplypackDigests_AllAvailable(t *testing.T) {
	allDigests := map[string]string{
		"io.complytime.opa":   cachetest.DigestA,
		"io.complytime.ampel": cachetest.DigestB,
	}
	available := []string{"io.complytime.opa", "io.complytime.ampel"}
	result := filterComplypackDigests(allDigests, available)
	assert.Equal(t, map[string]string{
		"io.complytime.opa":   cachetest.DigestA,
		"io.complytime.ampel": cachetest.DigestB,
	}, result)
}

func TestFilterComplypackDigests_Unavailable(t *testing.T) {
	allDigests := map[string]string{
		"io.complytime.opa":   cachetest.DigestA,
		"io.complytime.ampel": cachetest.DigestB,
	}
	// Only opa was available; ampel had no content.
	available := []string{"io.complytime.opa"}
	result := filterComplypackDigests(allDigests, available)
	assert.Equal(t, map[string]string{
		"io.complytime.opa": cachetest.DigestA,
	}, result)
	assert.NotContains(t, result, "io.complytime.ampel",
		"unavailable evaluator must not have digest recorded")
}

func TestFilterComplypackDigests_MixedAvailability(t *testing.T) {
	allDigests := map[string]string{
		"io.complytime.opa":     cachetest.DigestA,
		"io.complytime.ampel":   cachetest.DigestB,
		"io.complytime.kyverno": cachetest.DigestC,
	}
	available := []string{"io.complytime.opa", "io.complytime.kyverno"}
	result := filterComplypackDigests(allDigests, available)
	assert.Equal(t, map[string]string{
		"io.complytime.opa":     cachetest.DigestA,
		"io.complytime.kyverno": cachetest.DigestC,
	}, result)
	assert.NotContains(t, result, "io.complytime.ampel")
}

func TestFilterComplypackDigests_NoComplypacks(t *testing.T) {
	allDigests := map[string]string{
		"io.complytime.opa": cachetest.DigestA,
	}
	// No evaluators had complypack content available.
	result := filterComplypackDigests(allDigests, nil)
	assert.Empty(t, result, "nil availableEvaluators should produce empty digests")

	result = filterComplypackDigests(allDigests, []string{})
	assert.Empty(t, result, "empty availableEvaluators should produce empty digests")
}

// --- saveGenerationAndPrint integration tests ---

func TestSaveGenerationAndPrint_AllComplypacksAvailable(t *testing.T) {
	cacheDir := t.TempDir()
	baseDir := t.TempDir()

	// Set up cache state with two complypack entries.
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"test-repo": {Version: "1.0.0", Digest: cachetest.DigestA},
		},
		Complypacks: map[string]cache.PolicyState{
			"example.com/cp/opa":   {EvaluatorID: "io.complytime.opa", Digest: cachetest.DigestB},
			"example.com/cp/ampel": {EvaluatorID: "io.complytime.ampel", Digest: cachetest.DigestC},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	// Both evaluators had content available.
	err := saveGenerationAndPrint(cacheDir, baseDir, "test-repo", "test-eid", cachetest.DigestC,
		[]string{"io.complytime.opa", "io.complytime.ampel"},
		[]string{"io.complytime.opa", "io.complytime.ampel"},
		nil,
	)
	require.NoError(t, err)

	genState, err := policy.LoadGenerationState(baseDir, "test-repo")
	require.NoError(t, err)
	require.NotNil(t, genState)
	assert.Equal(t, cachetest.DigestA, genState.PolicyDigest)
	assert.Equal(t, cachetest.DigestC, genState.ResolvedTreeDigest)
	assert.Equal(t, map[string]string{
		"io.complytime.opa":   cachetest.DigestB,
		"io.complytime.ampel": cachetest.DigestC,
	}, genState.ComplypackDigests)
}

func TestSaveGenerationAndPrint_ComplypackUnavailable(t *testing.T) {
	cacheDir := t.TempDir()
	baseDir := t.TempDir()

	// State has a complypack entry, but content was not available.
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"test-repo": {Version: "1.0.0", Digest: cachetest.DigestA},
		},
		Complypacks: map[string]cache.PolicyState{
			"example.com/cp/opa": {EvaluatorID: "io.complytime.opa", Digest: cachetest.DigestB},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	// No evaluators had content available (cache deleted, etc).
	err := saveGenerationAndPrint(cacheDir, baseDir, "test-repo", "test-eid", cachetest.DigestC,
		[]string{"io.complytime.opa"},
		nil, // no available evaluators
		nil,
	)
	require.NoError(t, err)

	genState, err := policy.LoadGenerationState(baseDir, "test-repo")
	require.NoError(t, err)
	require.NotNil(t, genState)
	assert.Empty(t, genState.ComplypackDigests,
		"digest must be empty when complypack content was unavailable")
}

func TestSaveGenerationAndPrint_MixedAvailability(t *testing.T) {
	cacheDir := t.TempDir()
	baseDir := t.TempDir()

	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"test-repo": {Version: "1.0.0", Digest: cachetest.DigestA},
		},
		Complypacks: map[string]cache.PolicyState{
			"example.com/cp/opa":   {EvaluatorID: "io.complytime.opa", Digest: cachetest.DigestB},
			"example.com/cp/ampel": {EvaluatorID: "io.complytime.ampel", Digest: cachetest.DigestC},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	// Only opa had content available; ampel was missing.
	err := saveGenerationAndPrint(cacheDir, baseDir, "test-repo", "test-eid", cachetest.DigestC,
		[]string{"io.complytime.opa", "io.complytime.ampel"},
		[]string{"io.complytime.opa"}, // only opa available
		nil,
	)
	require.NoError(t, err)

	genState, err := policy.LoadGenerationState(baseDir, "test-repo")
	require.NoError(t, err)
	require.NotNil(t, genState)
	assert.Equal(t, map[string]string{
		"io.complytime.opa": cachetest.DigestB,
	}, genState.ComplypackDigests,
		"only available evaluator's digest should be recorded")
}

func TestSaveGenerationAndPrint_NoComplypacks(t *testing.T) {
	cacheDir := t.TempDir()
	baseDir := t.TempDir()

	// No complypack entries in state at all.
	state := &cache.State{
		Policies: map[string]cache.PolicyState{
			"test-repo": {Version: "1.0.0", Digest: cachetest.DigestA},
		},
		Complypacks: make(map[string]cache.PolicyState),
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	err := saveGenerationAndPrint(cacheDir, baseDir, "test-repo", "test-eid", cachetest.DigestC,
		[]string{"io.complytime.opa"},
		nil,
		nil,
	)
	require.NoError(t, err)

	genState, err := policy.LoadGenerationState(baseDir, "test-repo")
	require.NoError(t, err)
	require.NotNil(t, genState)
	assert.Empty(t, genState.ComplypackDigests,
		"no complypacks configured should produce empty digests")
}

// --- lazyLogWriter tests ---

func TestLazyLogWriter_Write_CreatesLogFile(t *testing.T) {
	baseDir := t.TempDir()
	// Pre-create the workspace directory to simulate an initialized workspace.
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, complytime.WorkspaceDir), 0700))

	w := &lazyLogWriter{}
	w.SetWorkspace(baseDir)

	n, err := w.Write([]byte("test log line\n"))

	require.NoError(t, err)
	assert.Equal(t, 14, n)

	logPath := filepath.Join(baseDir, complytime.WorkspaceDir, complytime.LogFileName)
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Equal(t, "test log line\n", string(content))

	require.NoError(t, w.Close())
}

func TestLazyLogWriter_Write_DefaultBaseDir(t *testing.T) {
	chdirTemp(t)
	// Pre-create the workspace directory to simulate an initialized workspace.
	require.NoError(t, os.MkdirAll(complytime.WorkspaceDir, 0700))

	w := &lazyLogWriter{}
	// No SetWorkspace call — should default to "."

	n, err := w.Write([]byte("default dir\n"))

	require.NoError(t, err)
	assert.Equal(t, 12, n)

	logPath := filepath.Join(".", complytime.WorkspaceDir, complytime.LogFileName)
	_, statErr := os.Stat(logPath)
	assert.NoError(t, statErr, "log file should exist in cwd .complytime/")

	require.NoError(t, w.Close())
}

func TestLazyLogWriter_Close_NilFile(t *testing.T) {
	w := &lazyLogWriter{}
	// Never written to — file is nil.
	assert.NoError(t, w.Close())
}

func TestLazyLogWriter_Write_MultipleWrites(t *testing.T) {
	baseDir := t.TempDir()
	// Pre-create the workspace directory to simulate an initialized workspace.
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, complytime.WorkspaceDir), 0700))

	w := &lazyLogWriter{}
	w.SetWorkspace(baseDir)

	_, err := w.Write([]byte("first\n"))
	require.NoError(t, err)
	_, err = w.Write([]byte("second\n"))
	require.NoError(t, err)

	require.NoError(t, w.Close())

	logPath := filepath.Join(baseDir, complytime.WorkspaceDir, complytime.LogFileName)
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Equal(t, "first\nsecond\n", string(content))
}

func TestLazyLogWriter_Write_SkipsWhenDirNotExists(t *testing.T) {
	baseDir := t.TempDir()
	// Do NOT pre-create the workspace directory.
	// The writer must not create it as a side effect.
	w := &lazyLogWriter{}
	w.SetWorkspace(baseDir)

	n, err := w.Write([]byte("should be discarded\n"))

	require.NoError(t, err)
	assert.Equal(t, 20, n)

	wsDir := filepath.Join(baseDir, complytime.WorkspaceDir)
	_, statErr := os.Stat(wsDir)
	assert.True(t, os.IsNotExist(statErr),
		"workspace directory must not be created as a side effect of logging")

	require.NoError(t, w.Close())
}

// --- New() tests ---

func TestNew_ReturnsValidCommand(t *testing.T) {
	cmd := New()
	require.NotNil(t, cmd)
	assert.Equal(t, "complyctl [command]", cmd.Use)

	// Verify workspace flag is registered as a persistent flag.
	wsFlag := cmd.PersistentFlags().Lookup("workspace")
	require.NotNil(t, wsFlag, "workspace flag should be registered")
	assert.Equal(t, "w", wsFlag.Shorthand)

	// Verify subcommands are registered.
	subNames := make([]string, 0, len(cmd.Commands()))
	for _, sub := range cmd.Commands() {
		subNames = append(subNames, sub.Name())
	}
	assert.Contains(t, subNames, "scan")
	assert.Contains(t, subNames, "init")
	assert.Contains(t, subNames, "doctor")
	assert.Contains(t, subNames, "get")
	assert.Contains(t, subNames, "generate")
	assert.Contains(t, subNames, "list")
	assert.Contains(t, subNames, "providers")
	assert.Contains(t, subNames, "version")
}

// TestNew_VersionFlagOutput verifies that `complyctl --version` produces
// the expected version output with all required fields.
func TestNew_VersionFlagOutput(t *testing.T) {
	cmd := New()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs([]string{"--version"})
	require.NoError(t, cmd.Execute())

	output := buf.String()
	require.NotEmpty(t, output, "--version flag should produce output")
	assert.Contains(t, output, "Version:")
	assert.Contains(t, output, "Go Version:")
	assert.Contains(t, output, "Git Commit:")
	assert.Contains(t, output, "Build Date:")
	assert.Contains(t, output, "Platform:")
}

// TestNew_VersionFlagMatchesSubcommand verifies that `complyctl --version`
// produces the same output as `complyctl version`.
func TestNew_VersionFlagMatchesSubcommand(t *testing.T) {
	// Generate the expected version string directly.
	var expected strings.Builder
	require.NoError(t, version.WriteVersion(&expected))

	// Run --version flag and capture its output.
	cmd := New()
	var flagOut bytes.Buffer
	cmd.SetOut(&flagOut)
	cmd.SetArgs([]string{"--version"})
	require.NoError(t, cmd.Execute())

	assert.Equal(t, expected.String(), flagOut.String(),
		"--version flag output must match version.WriteVersion output")
}

// TestNew_VersionFlagRegistered verifies that the --version flag is registered
// on the root command.
func TestNew_VersionFlagRegistered(t *testing.T) {
	cmd := New()
	vFlag := cmd.Flags().Lookup("version")
	require.NotNil(t, vFlag, "--version flag should be registered on root command")
	assert.Equal(t, "false", vFlag.DefValue)
}

func TestNew_PersistentPreRunSetsWorkspace(t *testing.T) {
	baseDir := t.TempDir()
	cmd := New()
	require.NotNil(t, cmd.PersistentPreRun)
	// Set the workspace flag and invoke PersistentPreRun.
	require.NoError(t, cmd.PersistentFlags().Set("workspace", baseDir))
	cmd.PersistentPreRun(cmd, nil)
	// Verify the log writer workspace was set by writing to it.
	_, err := lw.Write([]byte("test\n"))
	require.NoError(t, err)

	// PostRun closes the file.
	require.NotNil(t, cmd.PersistentPostRun)
	cmd.PersistentPostRun(cmd, nil)
}

// --- workspace resolution in run methods ---

func TestScanOptions_Run_WithWorkspaceFlag(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(minimalConfig), 0o600))

	o := &scanOptions{
		Common:   &Common{Workspace: dir},
		policyID: "test-policy",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	// Should get past workspace resolution — fail at a later stage (cache).
	assert.NotContains(t, err.Error(), "failed to load workspace config")
	// Should fail at cache lookup — confirms workspace resolution succeeded.
	assert.Contains(t, err.Error(), "not in cache")
}

func TestGenerateOptions_Run_WithWorkspaceFlag(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(minimalConfig), 0o600))

	o := &generateOptions{
		Common:   &Common{Workspace: dir},
		policyID: "test-policy",
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "failed to load workspace config")
	// Should fail at cache lookup — confirms workspace resolution succeeded.
	assert.Contains(t, err.Error(), "not in cache")
}

func TestGetOptions_Run_WithWorkspaceFlag(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(minimalConfig), 0o600))

	o := &getOptions{
		Common:   &Common{Workspace: dir},
		timeout:  5 * time.Second,
		cacheDir: t.TempDir(),
	}
	err := o.run(context.Background())
	require.Error(t, err)
	// Should get past workspace resolution — fail at cache/registry stage.
	assert.NotContains(t, err.Error(), "failed to load workspace config")
	// Should fail at registry sync — confirms workspace resolution succeeded.
	assert.Contains(t, err.Error(), "registry")
}

func TestListOptions_Run_WithWorkspaceFlag(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(minimalConfig), 0o600))

	tmpDir := t.TempDir()
	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Workspace: dir, Output: Output{Out: &buf}},
		cacheDir: tmpDir,
		dataDir:  tmpDir,
	}
	err := o.run(context.Background())
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "POLICY ID")
}

func TestInitOptions_Run_WithWorkspaceFlag_NoExistingConfig(t *testing.T) {
	dir := t.TempDir()
	o := &initOptions{Common: &Common{Workspace: dir}}

	// init calls promptPolicies which reads stdin — will get EOF immediately
	// and produce an empty config template.
	r, w, err := os.Pipe()
	require.NoError(t, err)
	w.Close()
	origStdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = origStdin })

	err = o.run()
	require.NoError(t, err)

	// Verify config was created in the workspace.
	configPath := filepath.Join(dir, ".complytime", "complytime.yaml")
	_, statErr := os.Stat(configPath)
	assert.NoError(t, statErr, "config file should be created in workspace")
}

func TestInitOptions_Run_WithWorkspaceFlag_AlreadyExists(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(minimalConfig), 0o600))

	o := &initOptions{Common: &Common{Workspace: dir}}
	err := o.run()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

// --- doctorCmd tests ---

func TestDoctorCmd_ReturnsCommand(t *testing.T) {
	common := &Common{}
	cmd := doctorCmd(common)
	require.NotNil(t, cmd)
	assert.Equal(t, "doctor", cmd.Use)

	// Verify verbose flag is registered.
	vFlag := cmd.Flags().Lookup("verbose")
	require.NotNil(t, vFlag)
}

func TestDoctorCmd_RunE_InvalidWorkspace(t *testing.T) {
	common := &Common{Workspace: "/nonexistent/path/xyz123"}
	cmd := doctorCmd(common)
	err := cmd.RunE(cmd, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestDoctorCmd_RunE_ValidWorkspace(t *testing.T) {
	dir := t.TempDir()
	// Create a minimal config so doctor doesn't get nil config.
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte("policies:\n  - url: registry.example.com/p:v1\ntargets: []"), 0o600))

	common := &Common{Workspace: dir}
	cmd := doctorCmd(common)
	// Doctor runs diagnostic checks and prints results. With a valid config
	// but no providers/cache it reports failures but does not error (non-blocking).
	err := cmd.RunE(cmd, nil)
	// May fail due to blocking checks (no providers found), which is expected.
	// The key assertion: it gets past workspace resolution successfully.
	if err != nil {
		assert.Contains(t, err.Error(), "blocking checks failed")
	}
}

// --- completeTargetIDs workspace resolution ---

func TestScanOptions_Run_InvalidWorkspacePath(t *testing.T) {
	o := &scanOptions{
		Common:  &Common{Workspace: "/nonexistent/path/xyz123"},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestGenerateOptions_Run_InvalidWorkspacePath(t *testing.T) {
	o := &generateOptions{
		Common:   &Common{Workspace: "/nonexistent/path/xyz123"},
		policyID: "test",
		timeout:  5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestGetOptions_Run_InvalidWorkspacePath(t *testing.T) {
	o := &getOptions{
		Common:  &Common{Workspace: "/nonexistent/path/xyz123"},
		timeout: 5 * time.Second,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

func TestListOptions_Run_InvalidWorkspacePath(t *testing.T) {
	tmpDir := t.TempDir()
	var buf bytes.Buffer
	o := &listOptions{
		Common:   &Common{Workspace: "/nonexistent/path/xyz123", Output: Output{Out: &buf}},
		cacheDir: tmpDir,
		dataDir:  tmpDir,
	}
	err := o.run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
}

// --- injectWorkspaceIntoTargets tests ---

func TestInjectWorkspaceIntoTargets_InjectsWorkspace(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "prod", Variables: map[string]string{"profile": "cis"}},
		{ID: "staging", Variables: map[string]string{"profile": "stig"}},
	}
	result := injectWorkspaceIntoTargets(targets, "/resolved/workspace")

	for _, target := range result {
		assert.Equal(t, "/resolved/workspace", target.Variables[complytime.WorkspaceVarKey])
	}
	assert.Equal(t, "cis", result[0].Variables["profile"])
	assert.Equal(t, "stig", result[1].Variables["profile"])
}

func TestInjectWorkspaceIntoTargets_DoesNotMutateOriginal(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "prod", Variables: map[string]string{"profile": "cis"}},
	}
	_ = injectWorkspaceIntoTargets(targets, "/workspace")

	_, hasWorkspace := targets[0].Variables[complytime.WorkspaceVarKey]
	assert.False(t, hasWorkspace, "original target variables must not be mutated")
}

func TestInjectWorkspaceIntoTargets_NilVariables(t *testing.T) {
	targets := []complytime.TargetConfig{
		{ID: "prod"},
	}
	result := injectWorkspaceIntoTargets(targets, "/workspace")

	assert.Equal(t, "/workspace", result[0].Variables[complytime.WorkspaceVarKey])
}

func TestInjectWorkspaceIntoTargets_EmptySlice(t *testing.T) {
	result := injectWorkspaceIntoTargets(nil, "/workspace")
	assert.Empty(t, result)
}

func TestCompleteTargetIDs_WithWorkspaceConfig(t *testing.T) {
	dir := t.TempDir()
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(configDir, "complytime.yaml"),
		[]byte(multiPolicyConfig), 0o600))

	// completeTargetIDs uses ResolveWorkspaceDir(""), which falls back to cwd.
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	ids, directive := completeTargetIDs(nil, nil, "")
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
	assert.Contains(t, ids, "prod")
	assert.Contains(t, ids, "staging")
}

// --- reverseMap tests ---

func TestReverseMap_Basic(t *testing.T) {
	m := map[string]string{"ap-1": "req-1", "ap-2": "req-2"}
	r := reverseMap(m)
	assert.Equal(t, "ap-1", r["req-1"])
	assert.Equal(t, "ap-2", r["req-2"])
	assert.Len(t, r, 2)
}

func TestReverseMap_Empty(t *testing.T) {
	r := reverseMap(map[string]string{})
	assert.Empty(t, r)
}

func TestReverseMap_Nil(t *testing.T) {
	r := reverseMap(nil)
	assert.Empty(t, r)
}

func TestReverseMap_OmitsAmbiguousPlanFallbacks(t *testing.T) {
	fallback := reverseMap(map[string]string{
		"plan-a": "shared", "plan-b": "shared", "plan-c": "shared", "unique": "req-2",
	})
	assert.Equal(t, map[string]string{"req-2": "unique"}, fallback)
	eval := output.NewLegacyEvaluator("policy", "target", "", nil, fallback, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "shared"}})
	logs := eval.GemaraLog().Evaluations[0].AssessmentLogs
	require.Len(t, logs, 1)
	assert.Nil(t, logs[0].Plan, "a requirement-only result cannot select among three plans")
}

// --- buildReqToComplypackRef tests ---

func TestBuildReqToComplypackRef_EmptyGroups(t *testing.T) {
	m := buildReqToComplypackRef(t.TempDir(), map[string]policy.EvaluatorGroup{})
	assert.Empty(t, m)
}

func TestBuildReqToComplypackRef_NoCacheState(t *testing.T) {
	groups := map[string]policy.EvaluatorGroup{
		"opa": {
			EvaluatorID: "opa",
			Configs:     []provider.AssessmentConfiguration{{PlanID: "plan-1", RequirementID: "req-1"}},
		},
	}
	m := buildReqToComplypackRef(t.TempDir(), groups)
	assert.Empty(t, m)
}

func TestBuildReqToComplypackRef_ResolvesRequirements(t *testing.T) {
	cacheDir := t.TempDir()
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"registry.example.com/complypacks/opa": {
				Digest:      cachetest.DigestA,
				EvaluatorID: "opa",
			},
			"registry.example.com/complypacks/kyverno": {
				Digest:      cachetest.DigestB,
				EvaluatorID: "kyverno",
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	groups := map[string]policy.EvaluatorGroup{
		"opa": {
			EvaluatorID: "opa",
			Configs: []provider.AssessmentConfiguration{
				{PlanID: "plan-1", RequirementID: "req-1"},
				{PlanID: "plan-2", RequirementID: "req-2"},
			},
		},
		"kyverno": {
			EvaluatorID: "kyverno",
			Configs: []provider.AssessmentConfiguration{
				{RequirementID: "req-3"},
			},
		},
	}
	m := buildReqToComplypackRef(cacheDir, groups)
	assert.Equal(t, "registry.example.com/complypacks/opa@"+cachetest.DigestA, m["plan-1"])
	assert.Equal(t, "registry.example.com/complypacks/opa@"+cachetest.DigestA, m["plan-2"])
	assert.Equal(t, "registry.example.com/complypacks/kyverno@"+cachetest.DigestB, m["req-3"])
}

// --- validateUniqueEvaluatorIDs tests ---

func TestValidateUniqueEvaluatorIDs_NoDuplicates(t *testing.T) {
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"complypacks/opa":   {EvaluatorID: "opa", Digest: cachetest.DigestA},
			"complypacks/ampel": {EvaluatorID: "ampel", Digest: cachetest.DigestB},
		},
	}
	complypacks := []complytime.PolicyEntry{
		{URL: "reg.io/complypacks/opa:v1.0"},
		{URL: "reg.io/complypacks/ampel:v1.0"},
	}
	err := validateUniqueEvaluatorIDs(state, complypacks)
	assert.NoError(t, err)
}

func TestValidateUniqueEvaluatorIDs_DuplicateDetected(t *testing.T) {
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"complypacks/opa-a": {EvaluatorID: "opa", Digest: cachetest.DigestA},
			"complypacks/opa-b": {EvaluatorID: "opa", Digest: cachetest.DigestB},
		},
	}
	complypacks := []complytime.PolicyEntry{
		{URL: "reg.io/complypacks/opa-a:v1.0"},
		{URL: "reg.io/complypacks/opa-b:v2.0"},
	}
	err := validateUniqueEvaluatorIDs(state, complypacks)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `duplicate evaluator-id "opa"`)
	assert.Contains(t, err.Error(), "complypacks/opa-a")
	assert.Contains(t, err.Error(), "complypacks/opa-b")
	assert.Contains(t, err.Error(), "remove one of the conflicting entries")
}

func TestValidateUniqueEvaluatorIDs_SingleEntry(t *testing.T) {
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"complypacks/opa": {EvaluatorID: "opa", Digest: cachetest.DigestA},
		},
	}
	complypacks := []complytime.PolicyEntry{
		{URL: "reg.io/complypacks/opa:v1.0"},
	}
	err := validateUniqueEvaluatorIDs(state, complypacks)
	assert.NoError(t, err)
}

func TestValidateUniqueEvaluatorIDs_EmptyState(t *testing.T) {
	state := &cache.State{
		Complypacks: make(map[string]cache.PolicyState),
	}
	complypacks := []complytime.PolicyEntry{
		{URL: "reg.io/complypacks/opa:v1.0"},
	}
	err := validateUniqueEvaluatorIDs(state, complypacks)
	assert.NoError(t, err)
}

func TestBuildReqToComplypackRef_SkipsMissingDigest(t *testing.T) {
	cacheDir := t.TempDir()
	state := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"registry.example.com/complypacks/opa": {
				Digest:      "",
				EvaluatorID: "opa",
			},
		},
	}
	require.NoError(t, cache.SaveState(state, cacheDir))

	groups := map[string]policy.EvaluatorGroup{
		"opa": {
			EvaluatorID: "opa",
			Configs:     []provider.AssessmentConfiguration{{PlanID: "plan-1", RequirementID: "req-1"}},
		},
	}
	m := buildReqToComplypackRef(cacheDir, groups)
	assert.Empty(t, m)
}

// --- invalidateGenerationForComplypack tests ---

func TestInvalidateGenerationForComplypack_InvalidatesOnFetch(t *testing.T) {
	baseDir := t.TempDir()
	cacheDir := t.TempDir()

	// 1. Seed generation state referencing the "opa" evaluator.
	genState := &policy.GenerationState{
		PolicyID:     "test-policy",
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{"opa"},
	}
	require.NoError(t, policy.SaveGenerationState(baseDir, "test-policy", genState))

	// 2. Seed evaluator artifact directory.
	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "opa")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "scan-config.json"), []byte("{}"), 0600))

	// 3. Seed cache state with a complypack entry mapping repository to evaluator.
	cacheState := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"registry.example.com/packs/opa": {
				Version:     "1.0.0",
				Digest:      cachetest.DigestB,
				EvaluatorID: "opa",
			},
		},
	}
	require.NoError(t, cache.SaveState(cacheState, cacheDir))

	// Reload state from disk (simulates the real flow).
	loadedState, err := cache.LoadState(cacheDir)
	require.NoError(t, err)

	// 4. Call invalidateGenerationForComplypack.
	require.NoError(t, invalidateGenerationForComplypack(loadedState, "registry.example.com/packs/opa", baseDir))

	// 5. Verify generation state file is removed.
	loaded, err := policy.LoadGenerationState(baseDir, "test-policy")
	assert.NoError(t, err)
	assert.Nil(t, loaded, "generation state should be deleted after invalidation")

	// 6. Verify evaluator artifact directory is removed.
	_, statErr := os.Stat(evalDir)
	assert.True(t, os.IsNotExist(statErr), "evaluator artifact dir should be removed")
}

func TestInvalidateGenerationForComplypack_NoOpWhenRepositoryUnknown(t *testing.T) {
	baseDir := t.TempDir()
	cacheDir := t.TempDir()

	// Seed generation state that should NOT be touched.
	genState := &policy.GenerationState{
		PolicyID:     "test-policy",
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{"opa"},
	}
	require.NoError(t, policy.SaveGenerationState(baseDir, "test-policy", genState))

	// Empty cache state — no complypack entry for the repository.
	cacheState := &cache.State{
		Complypacks: make(map[string]cache.PolicyState),
	}
	require.NoError(t, cache.SaveState(cacheState, cacheDir))
	loadedState, err := cache.LoadState(cacheDir)
	require.NoError(t, err)

	require.NoError(t, invalidateGenerationForComplypack(loadedState, "registry.example.com/packs/unknown", baseDir))

	// Generation state should be preserved.
	loaded, err := policy.LoadGenerationState(baseDir, "test-policy")
	assert.NoError(t, err)
	assert.NotNil(t, loaded, "generation state should be preserved when repository is unknown")
}

func TestInvalidateGenerationForComplypack_NestedPolicyID(t *testing.T) {
	baseDir := t.TempDir()
	cacheDir := t.TempDir()

	genState := &policy.GenerationState{
		PolicyID:     "policies/nested-policy",
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{"opa"},
	}
	require.NoError(t, policy.SaveGenerationState(baseDir, "policies/nested-policy", genState))

	evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, "opa")
	require.NoError(t, os.MkdirAll(evalDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(evalDir, "scan-config.json"), []byte("{}"), 0600))

	cacheState := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"registry.example.com/packs/opa": {
				Version:     "1.0.0",
				Digest:      cachetest.DigestB,
				EvaluatorID: "opa",
			},
		},
	}
	require.NoError(t, cache.SaveState(cacheState, cacheDir))
	loadedState, err := cache.LoadState(cacheDir)
	require.NoError(t, err)

	require.NoError(t, invalidateGenerationForComplypack(loadedState, "registry.example.com/packs/opa", baseDir))

	loaded, err := policy.LoadGenerationState(baseDir, "policies/nested-policy")
	assert.NoError(t, err)
	assert.Nil(t, loaded, "nested generation state should be deleted after invalidation")

	_, statErr := os.Stat(evalDir)
	assert.True(t, os.IsNotExist(statErr), "evaluator artifact dir should be removed")
}

func TestInvalidateGenerationForComplypack_NoOpWhenEvaluatorIDEmpty(t *testing.T) {
	baseDir := t.TempDir()
	cacheDir := t.TempDir()

	// Seed generation state that should NOT be touched.
	genState := &policy.GenerationState{
		PolicyID:     "test-policy",
		PolicyDigest: cachetest.DigestA,
		EvaluatorIDs: []string{"opa"},
	}
	require.NoError(t, policy.SaveGenerationState(baseDir, "test-policy", genState))

	// Complypack entry exists but has empty evaluator ID.
	cacheState := &cache.State{
		Complypacks: map[string]cache.PolicyState{
			"registry.example.com/packs/opa": {
				Version:     "1.0.0",
				Digest:      cachetest.DigestB,
				EvaluatorID: "",
			},
		},
	}
	require.NoError(t, cache.SaveState(cacheState, cacheDir))
	loadedState, err := cache.LoadState(cacheDir)
	require.NoError(t, err)

	require.NoError(t, invalidateGenerationForComplypack(loadedState, "registry.example.com/packs/opa", baseDir))

	// Generation state should be preserved.
	loaded, err := policy.LoadGenerationState(baseDir, "test-policy")
	assert.NoError(t, err)
	assert.NotNil(t, loaded, "generation state should be preserved when evaluator ID is empty")
}

// --- enableDebug tests ---

// saveLogger saves the package-level logger and lw, restoring them on cleanup.
// Tests that call saveLogger mutate package-level state and MUST NOT use t.Parallel().
func saveLogger(t *testing.T) {
	t.Helper()
	origLogger := logger
	origLw := lw
	t.Cleanup(func() {
		logger = origLogger
		lw = origLw
	})
}

// TestEnableDebug_True verifies that enableDebug with debug=true reconstructs
// the logger so that a subsequent Debug call writes output containing "DEBUG"
// to the stderr pipe.
func TestEnableDebug_True(t *testing.T) {
	saveLogger(t)

	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()

	var fileBuf bytes.Buffer
	opts := &Common{Debug: true}
	enableDebug(opts, &fileBuf, w)
	logger.Debug("test message")
	w.Close()

	var output bytes.Buffer
	_, _ = io.Copy(&output, r)
	assert.Contains(t, output.String(), "DEBUG")
	assert.Contains(t, output.String(), "test message")
}

// TestEnableDebug_False verifies that enableDebug with debug=false produces
// no output on the stderr pipe.
func TestEnableDebug_False(t *testing.T) {
	saveLogger(t)

	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()

	var fileBuf bytes.Buffer
	opts := &Common{Debug: false}
	enableDebug(opts, &fileBuf, w)
	logger.Debug("should not appear")
	w.Close()

	var output bytes.Buffer
	_, _ = io.Copy(&output, r)
	assert.Empty(t, output.String())
}

// TestDebugHint_AppearsOnStderr verifies that when --debug is active,
// PersistentPreRun prints "Debug log:" to stderr before any debug log lines.
func TestDebugHint_AppearsOnStderr(t *testing.T) {
	saveLogger(t)
	chdirTemp(t)

	// Capture os.Stderr via pipe.
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = origStderr })

	cmd := New()
	cmd.SetArgs([]string{"--debug", "version"})
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	_ = cmd.Execute()
	w.Close()

	var stderrBuf bytes.Buffer
	_, _ = io.Copy(&stderrBuf, r)
	output := stderrBuf.String()
	assert.Contains(t, output, "Debug log:")
	assert.Contains(t, output, complytime.LogFileName)

	// Verify the hint appears before any DEBUG log lines.
	hintIdx := strings.Index(output, "Debug log:")
	debugIdx := strings.Index(output, "DEBUG")
	if debugIdx >= 0 {
		assert.Less(t, hintIdx, debugIdx,
			"Debug log hint should appear before DEBUG log lines")
	}
}

// TestDebugHint_AbsentWithoutDebug verifies that no "Debug log:" hint appears
// on stderr when --debug is not set.
func TestDebugHint_AbsentWithoutDebug(t *testing.T) {
	saveLogger(t)
	chdirTemp(t)

	origStderr := os.Stderr
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = origStderr })

	cmd := New()
	cmd.SetArgs([]string{"version"})
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	_ = cmd.Execute()
	w.Close()

	var stderrBuf bytes.Buffer
	_, _ = io.Copy(&stderrBuf, r)
	assert.NotContains(t, stderrBuf.String(), "Debug log:")
}

// TestDebugFlagDescription verifies the --debug flag description text.
func TestDebugFlagDescription(t *testing.T) {
	cmd := New()
	f := cmd.PersistentFlags().Lookup("debug")
	require.NotNil(t, f)
	assert.Equal(t, "output debug logs to stderr and log file (clean uses stderr only)", f.Usage)
}

// TestEnableDebug_NonexistentLogDir verifies that when the workspace directory
// does not exist, debug output still appears on stderr and the writer silently
// skips log file creation without creating directories as a side effect.
func TestEnableDebug_NonexistentLogDir(t *testing.T) {
	saveLogger(t)

	// Use a path where the workspace directory does not exist.
	baseDir := t.TempDir()
	testLw := &lazyLogWriter{}
	testLw.SetWorkspace(filepath.Join(baseDir, "nonexistent"))
	lw = testLw

	// Capture stderr via pipe.
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = origStderr })

	opts := &Common{Debug: true}
	enableDebug(opts, testLw, w)
	logger.Debug("debug despite missing dir")

	// Trigger the lazyLogWriter to attempt file creation.
	_, _ = testLw.Write([]byte("trigger\n"))

	w.Close()

	var stderrBuf bytes.Buffer
	_, _ = io.Copy(&stderrBuf, r)
	output := stderrBuf.String()

	// Debug output should still appear on stderr even though the log file
	// could not be created.
	assert.Contains(t, output, "DEBUG")
	assert.Contains(t, output, "debug despite missing dir")

	// No directory should have been created as a side effect.
	wsDir := filepath.Join(baseDir, "nonexistent", complytime.WorkspaceDir)
	_, statErr := os.Stat(wsDir)
	assert.True(t, os.IsNotExist(statErr),
		"workspace directory must not be created as a side effect")
}

// TestEnableDebug_NoColor verifies that with NO_COLOR=1, enableDebug does not
// force a color profile and stderr output contains no ANSI escape sequences.
func TestEnableDebug_NoColor(t *testing.T) {
	saveLogger(t)
	t.Setenv("NO_COLOR", "1")

	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()

	var fileBuf bytes.Buffer
	opts := &Common{Debug: true}
	enableDebug(opts, &fileBuf, w)
	logger.Debug("no color message")
	w.Close()

	var output bytes.Buffer
	_, _ = io.Copy(&output, r)
	// Verify output exists (debug is still active).
	assert.Contains(t, output.String(), "no color message")
	// Verify no ANSI escape sequences (ESC [ = \x1b[).
	assert.NotContains(t, output.String(), "\x1b[",
		"output should not contain ANSI escape sequences when NO_COLOR is set")
}

// --- formatPolicySummary tests ---

func TestFormatPolicySummary_TitleAndEvaluator(t *testing.T) {
	meta := policy.PolicyMetadata{
		Title:           "CIS Fedora Linux",
		EvaluatorID:     "openscap",
		ControlCount:    42,
		AssessmentCount: 38,
	}
	result := formatPolicySummary(meta)
	assert.Contains(t, result, "Policy: CIS Fedora Linux (openscap)")
	assert.Contains(t, result, "Controls: 42 | Assessments: 38")
}

func TestFormatPolicySummary_TitleOnly(t *testing.T) {
	meta := policy.PolicyMetadata{
		Title:           "Multi-Evaluator Policy",
		EvaluatorID:     "",
		ControlCount:    10,
		AssessmentCount: 5,
	}
	result := formatPolicySummary(meta)
	assert.Contains(t, result, "Policy: Multi-Evaluator Policy")
	assert.NotContains(t, result, "()")
	assert.Contains(t, result, "Controls: 10 | Assessments: 5")
}

func TestFormatPolicySummary_EvaluatorOnly(t *testing.T) {
	meta := policy.PolicyMetadata{
		Title:           "",
		EvaluatorID:     "opa",
		ControlCount:    7,
		AssessmentCount: 3,
	}
	result := formatPolicySummary(meta)
	assert.Contains(t, result, "Policy: opa")
	assert.NotContains(t, result, "(opa)")
	assert.Contains(t, result, "Controls: 7 | Assessments: 3")
}

func TestFormatPolicySummary_BothEmpty(t *testing.T) {
	meta := policy.PolicyMetadata{
		Title:           "",
		EvaluatorID:     "",
		ControlCount:    0,
		AssessmentCount: 0,
	}
	result := formatPolicySummary(meta)
	assert.Empty(t, result,
		"should return empty string when no metadata is available")
}

func TestFormatPolicySummary_ZeroCounts(t *testing.T) {
	meta := policy.PolicyMetadata{
		Title:           "Empty Policy",
		EvaluatorID:     "ampel",
		ControlCount:    0,
		AssessmentCount: 0,
	}
	result := formatPolicySummary(meta)
	assert.Contains(t, result, "Policy: Empty Policy (ampel)")
	assert.Contains(t, result, "Controls: 0 | Assessments: 0")
}

func TestFormatPolicySummary_CountsOnlyNoTitleNoEval(t *testing.T) {
	// Edge case: counts are non-zero but title and evaluator
	// are empty. Should still show the counts line.
	meta := policy.PolicyMetadata{
		Title:           "",
		EvaluatorID:     "",
		ControlCount:    5,
		AssessmentCount: 3,
	}
	result := formatPolicySummary(meta)
	assert.Contains(t, result, "Controls: 5 | Assessments: 3")
	assert.NotContains(t, result, "Policy:")
}
