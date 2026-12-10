// SPDX-License-Identifier: Apache-2.0

//go:build e2e

// End-to-end tests for the complytime CLI exercising the full Gemara workflow.
// Uses an in-process mock OCI registry and the complyctl-provider-test binary.
//
// Run:
//
//	make test-e2e
//
// Or manually:
//
//	make build build-test-provider
//	go test -tags=e2e -mod=vendor ./tests/e2e/... -v -count=1 -timeout 120s
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

const testPolicyID = "nist-800-53-r5"

func TestE2E_CleanActualBinarySingleOwner(t *testing.T) {
	binary := locateBinary(t)
	workspace := t.TempDir()
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	require.NoError(t, err)
	support := access.CheckCleanupSupport()
	require.NoError(t, access.Close())
	if support != nil {
		require.ErrorIs(t, support, workspacecoord.ErrUnsupportedFilesystem)
		t.Skipf("requires cleanup-supported fixture storage: %v", support)
	}
	eval := output.NewEvaluator("failed", "target", "", nil, nil, nil, nil)
	dir := filepath.Join(workspace, ".complytime", "scan")
	log, err := eval.Write(dir, "json")
	require.NoError(t, err)
	md := output.NewMarkdown("failed", eval.GemaraLog())
	md.SetEmbedEvaluationLog(log)
	markdown, err := md.Write(dir)
	require.NoError(t, err)
	for _, format := range []string{"human", "text", "json"} {
		cmd := exec.Command(binary, "clean", "--workspace", workspace, "--older-than", "30d", "--dry-run", "--format", format)
		cmd.Dir, cmd.Env = workspace, buildEnv(t.TempDir())
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		var exit *exec.ExitError
		require.ErrorAs(t, cmd.Run(), &exit)
		assert.Equal(t, 1, exit.ExitCode())
		assert.Empty(t, stderr.String(), "the real main must not repeat rendered cleanup diagnostics")
		if format != "json" {
			if format == "human" {
				assert.Equal(t, 1, strings.Count(stdout.String(), "❌"))
				assert.NotContains(t, stdout.String(), "✅")
			} else {
				assert.NotContains(t, stdout.String(), "❌")
			}
			assert.Equal(t, 1, strings.Count(stdout.String(), "report has no establishable evaluation age"))
			for _, path := range []string{log, markdown} {
				relative, err := filepath.Rel(workspace, path)
				require.NoError(t, err)
				assert.Equal(t, 1, strings.Count(stdout.String(), relative))
			}
		} else {
			var wire map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &wire), "one stdout document")
			assert.Equal(t, "1", string(wire["schema_version"]))
			assert.NotEqual(t, "null", string(wire["error"]))
		}
	}
	for _, format := range []string{"human", "text", "json"} {
		t.Run("broken-stdout-retains-actual-progress-"+format, func(t *testing.T) {
			unit := filepath.Join(".complytime", "opa", "results", "orphan", "evaluation-20200101T000000Z-0123456789abcdef0123456789abcdef")
			require.NoError(t, os.MkdirAll(filepath.Join(workspace, unit), 0o700))
			proof := filepath.Join(unit, "proof.json")
			require.NoError(t, os.WriteFile(filepath.Join(workspace, proof), []byte("proof"), 0o600))
			read, write, err := os.Pipe()
			require.NoError(t, err)
			require.NoError(t, read.Close())
			defer func() { require.NoError(t, write.Close()) }()
			cmd := exec.Command(binary, "clean", "--workspace", workspace, "--older-than", "30d", "--format", format)
			cmd.Dir, cmd.Env = workspace, buildEnv(t.TempDir())
			var stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = write, &stderr
			require.Error(t, cmd.Run())
			assert.NoDirExists(t, filepath.Join(workspace, unit), "the independent old orphan really was removed")
			assert.Contains(t, stderr.String(), "Cleanup output failed")
			assert.Contains(t, stderr.String(), "broken pipe")
			assert.Contains(t, stderr.String(), `removed `+fmt.Sprintf("%q", proof))
			assert.NotContains(t, stderr.String(), "✅")
			if format == "human" {
				assert.Equal(t, 1, strings.Count(stderr.String(), "❌"))
			} else {
				assert.NotContains(t, stderr.String(), "❌")
			}
			assert.FileExists(t, log)
			assert.FileExists(t, markdown)
		})
	}
}

func TestE2E_CleanPresentationDefaultsAndNoop(t *testing.T) {
	binary := locateBinary(t)
	workspace := t.TempDir()
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	require.NoError(t, err)
	support := access.CheckCleanupSupport()
	require.NoError(t, access.Close())
	if support != nil {
		require.ErrorIs(t, support, workspacecoord.ErrUnsupportedFilesystem)
		t.Skip("requires cleanup-supported runtime fixture")
	}
	for _, format := range []string{"default", "human", "text", "json"} {
		for _, preview := range []bool{false, true} {
			args := []string{"clean", "--workspace", workspace, "--older-than", "30d"}
			if format != "default" {
				args = append(args, "--format", format)
			}
			if preview {
				args = append(args, "--dry-run")
			}
			cmd := exec.Command(binary, args...)
			cmd.Dir = workspace
			cmd.Env = append(buildEnv(t.TempDir()), "NO_COLOR=")
			var out, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &stderr
			require.NoError(t, cmd.Run(), stderr.String())
			assert.Empty(t, stderr.String())
			if format == "default" || format == "human" {
				assert.Equal(t, 1, strings.Count(out.String(), "✅"))
				assert.NotContains(t, out.String(), "❌")
			} else {
				assert.NotContains(t, out.String(), "✅")
				assert.NotContains(t, out.String(), "❌")
			}
			if format == "json" {
				var wire map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(out.Bytes(), &wire))
				assert.Equal(t, "1", string(wire["schema_version"]))
				assert.Equal(t, "null", string(wire["error"]))
			} else {
				assert.Contains(t, out.String(), "Nothing to clean")
			}
			if !preview {
				t.Logf("%s output:\n%s", format, out.String())
			}
		}
	}
}

func TestE2E_ResolvedTreeGenerationFreshness(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()
	homeDir, workDir := t.TempDir(), t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)
	runComplytime(t, binary, workDir, env, "get")

	// Automatic generation must persist the identifier after provider success.
	out := runComplytime(t, binary, workDir, env, "scan", "--policy-id", testPolicyID)
	assert.Contains(t, out, "No prior generation found")
	state, err := policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	require.NotNil(t, state)
	assert.Regexp(t, `^sha256:[a-f0-9]{64}$`, state.ResolvedTreeDigest)
	// The test provider keeps generated configuration in memory rather than
	// writing files. Supply its on-disk artifact fixture for the reuse check.
	artifactDir := filepath.Join(workDir, complytime.WorkspaceDir, "test")
	require.NoError(t, os.MkdirAll(artifactDir, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(artifactDir, "generated.json"), []byte("{}"), 0600))
	archiveReports := func() {
		t.Helper()
		// This fixture tests generation reuse, not same-second report name
		// collisions. Preserve prior publications outside the active report
		// roots so every rescan can reach the unchanged freshness assertions.
		archive := t.TempDir()
		for _, relative := range []string{filepath.Join(complytime.WorkspaceDir, complytime.ScanOutputDir),
			filepath.Join(complytime.WorkspaceDir, "coordination", "report-publications")} {
			original := filepath.Join(workDir, relative)
			_, err := os.Stat(original)
			if os.IsNotExist(err) {
				continue
			}
			require.NoError(t, err)
			require.NoError(t, os.Rename(original, filepath.Join(archive, filepath.Base(relative))))
		}
	}
	assertReuse := func() {
		t.Helper()
		archiveReports()
		cmd := exec.Command(binary, "scan", "--policy-id", testPolicyID)
		cmd.Dir, cmd.Env = workDir, env
		output, err := cmd.CombinedOutput()
		// A new test-provider process has no in-memory plans. Its empty scan
		// is expected here; generation freshness is checked before scanning.
		require.Error(t, err)
		assert.Contains(t, string(output), "zero assessed requirements")
		assert.Contains(t, string(output), "Reusing generated artifacts")
		assert.NotContains(t, string(output), "Generating policy artifacts")
	}
	assertReuse()
	reused, err := policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	assert.Equal(t, state, reused, "reuse must not rewrite successful generation state")

	// Explicit generate shares the same resolved-tree identity.
	runComplytime(t, binary, workDir, env, "generate", "--policy-id", testPolicyID)
	explicit, err := policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	assert.Equal(t, state.ResolvedTreeDigest, explicit.ResolvedTreeDigest)

	// Old projection-version state upgrades once despite existing artifacts.
	legacy := fmt.Sprintf(`{"policy_id":%q,"policy_digest":%q,
		"projection_version":1,"evaluator_ids":["test"]}`, testPolicyID, state.PolicyDigest)
	statePath := filepath.Join(workDir, complytime.WorkspaceDir, "generation", testPolicyID+".json")
	require.NoError(t, os.WriteFile(statePath, []byte(legacy), 0600))
	archiveReports()
	out = runComplytime(t, binary, workDir, env, "scan", "--policy-id", testPolicyID)
	assert.Contains(t, out, "regenerating")
	upgraded, err := policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	assert.Equal(t, state.ResolvedTreeDigest, upgraded.ResolvedTreeDigest)
	assertReuse()
}

// TestE2E_FullWorkflow exercises the entire Gemara workflow:
//  1. complytime get    — fetch policies from mock OCI registry into cache
//  2. complytime list   — verify cached policies appear
//  3. complytime generate — resolve policy graph, invoke test provider
//  4. complytime scan --format oscal  — produce OSCAL assessment-results
//  5. complytime scan --format pretty — produce Markdown report
//  6. complytime scan --format sarif  — produce SARIF report
func TestE2E_FullWorkflow(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	// Step 1: get
	t.Run("get", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env, "get")
		t.Log(out)
		assert.Contains(t, out, "Synchronization completed.")

		policyCacheDir := filepath.Join(cacheDir(homeDir), "policies", testPolicyID)
		assert.DirExists(t, policyCacheDir, "policy cache directory must exist after get")
		assert.FileExists(t, filepath.Join(policyCacheDir, "oci-layout"), "OCI layout marker required")

		stateFile := filepath.Join(dataDir(homeDir), "state.json")
		assert.FileExists(t, stateFile, "state.json must track synced policies")

		stateData, err := os.ReadFile(stateFile)
		require.NoError(t, err)
		assert.Contains(t, string(stateData), testPolicyID)
	})

	// Step 2: list
	t.Run("list", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env, "list")
		t.Log(out)
		assert.Contains(t, out, testPolicyID)
	})

	// Step 3: generate
	t.Run("generate", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env,
			"generate", "--policy-id", testPolicyID)
		t.Log(out)
		assert.Contains(t, out, "Generation completed.")
	})

	// Step 4: scan --format oscal
	t.Run("scan_oscal", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-oscal")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "oscal")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		evalLogFile := assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		oscalFile := assertOutputFile(t, evalDir, "assessment-results-", ".json")

		// Verify provider-reported mapping references appear in the EvaluationLog.
		// The test provider emits {ID:"test-source"} — this validates the full
		// pipeline from provider ScanResponse through merge to YAML output.
		evalLogData, err := os.ReadFile(evalLogFile)
		require.NoError(t, err)
		assert.Contains(t, string(evalLogData), "test-source",
			"EvaluationLog must contain provider-reported mapping reference")

		data, err := os.ReadFile(oscalFile)
		require.NoError(t, err)
		var doc map[string]interface{}
		require.NoError(t, json.Unmarshal(data, &doc))
		ar, ok := doc["assessment-results"].(map[string]interface{})
		require.True(t, ok, "must have assessment-results root key")
		assert.Contains(t, ar, "uuid")
		assert.Contains(t, ar, "metadata")
		assert.Contains(t, ar, "results")

		meta := ar["metadata"].(map[string]interface{})
		assert.Equal(t, "1.1.3", meta["oscal-version"])
	})

	// Step 5: scan --format pretty
	t.Run("scan_pretty", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-pretty")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "pretty")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		mdFile := assertOutputFile(t, evalDir, "report-", ".md")

		data, err := os.ReadFile(mdFile)
		require.NoError(t, err)
		assert.Contains(t, string(data), "Compliance Scan Report")
		assert.Contains(t, string(data), testPolicyID)
	})

	// Step 6: scan --format sarif
	t.Run("scan_sarif", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-sarif")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "sarif")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		sarifFile := assertOutputFile(t, evalDir, "scan-", ".json")

		data, err := os.ReadFile(sarifFile)
		require.NoError(t, err)
		var doc map[string]interface{}
		require.NoError(t, json.Unmarshal(data, &doc))
		assert.Contains(t, doc, "$schema", "SARIF must have $schema")
		assert.Equal(t, "2.1.0", doc["version"], "SARIF version must be 2.1.0")
	})
}

// TestE2E_PolicyCache verifies the OCI cache structure and state tracking after get.
func TestE2E_PolicyCache(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	runComplytime(t, binary, workDir, env, "get")

	storePath := filepath.Join(cacheDir(homeDir), "policies", testPolicyID)
	assert.DirExists(t, storePath)
	assert.FileExists(t, filepath.Join(storePath, "oci-layout"))

	stateFile := filepath.Join(dataDir(homeDir), "state.json")
	stateData, err := os.ReadFile(stateFile)
	require.NoError(t, err)

	var state map[string]interface{}
	require.NoError(t, json.Unmarshal(stateData, &state))

	policies, ok := state["policies"].(map[string]interface{})
	require.True(t, ok, "state.json must contain policies map")

	policyState, ok := policies[testPolicyID].(map[string]interface{})
	require.True(t, ok, "state.json must track policy %s", testPolicyID)
	assert.NotEmpty(t, policyState["digest"])
	assert.NotEmpty(t, policyState["version"])
}

// TestE2E_LocalOCIImport verifies that a digest-pinned local OCI layout can
// provision policy and complypack caches without a registry, then support scan.
func TestE2E_LocalOCIImport(t *testing.T) {
	binary := locateBinary(t)
	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	layoutPath, policyDigest, complypackDigest := createLocalOCIImportLayout(t)
	writeLocalOCIImportWorkspaceConfig(t, workDir, policyDigest, complypackDigest)
	env := buildEnv(homeDir)

	out := runComplytime(t, binary, workDir, env, "get", "--from-oci-layout", layoutPath)
	t.Log(out)
	assert.Contains(t, out, "Synchronization completed.")
	assert.Contains(t, out, "Complypack synchronization completed.")

	policyCache := filepath.Join(cacheDir(homeDir), "policies", "policies", "local-policy")
	assert.FileExists(t, filepath.Join(policyCache, "oci-layout"))

	state, err := cache.LoadState(dataDir(homeDir))
	require.NoError(t, err)
	policyState, found := state.GetPolicyState("policies/local-policy")
	require.True(t, found)
	assert.Equal(t, policyDigest, policyState.Digest)
	assert.Equal(t, policyDigest, policyState.Version)
	assert.Equal(t, "Test Policy", policyState.PolicyTitle)
	assert.Equal(t, "test", policyState.PolicyEvaluator)
	assert.Equal(t, 2, policyState.ControlCount)
	assert.Equal(t, 2, policyState.AssessmentCount)
	assert.False(t, policyState.Verified)

	complypackState, found := state.GetComplypackState("complypacks/local-import")
	require.True(t, found)
	assert.Equal(t, complypackDigest, complypackState.Digest)
	assert.Equal(t, "1.0.0", complypackState.Version)
	assert.Equal(t, "io.complytime.test", complypackState.EvaluatorID)
	assert.False(t, complypackState.Verified)
	assert.FileExists(t, filepath.Join(
		cacheDir(homeDir), "complypacks", "io.complytime.test", "1.0.0", "content.tar.gz",
	))

	listOut := runComplytime(t, binary, workDir, env, "list")
	assert.Contains(t, listOut, "local-policy")
	assert.Contains(t, listOut, "No")

	scanOut := runComplytime(t, binary, workDir, env, "scan", "--policy-id", "local-policy")
	assert.Contains(t, scanOut, "requirements:")
	assertOutputFile(t, filepath.Join(workDir, complytime.WorkspaceDir, complytime.ScanOutputDir), "evaluation-log-", ".yaml")
}

// TestE2E_MultiplePolicies verifies fetching and listing multiple policies.
func TestE2E_MultiplePolicies(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	env := buildEnv(homeDir)

	configYAML := fmt.Sprintf(`policies:
  - url: %s/nist-800-53-r5
    id: nist-800-53-r5
  - url: %s/cis-benchmark
    id: cis-benchmark
targets:
  - id: multi-target
    policies:
      - nist-800-53-r5
      - cis-benchmark
    variables:
      env: test
`, srv.URL, srv.URL)
	configDir := filepath.Join(workDir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(configYAML), 0644))

	out := runComplytime(t, binary, workDir, env, "get")
	t.Log(out)
	assert.Contains(t, out, "Synchronization completed.")

	listOut := runComplytime(t, binary, workDir, env, "list")
	t.Log(listOut)
	assert.Contains(t, listOut, "nist-800-53-r5")
	assert.Contains(t, listOut, "cis-benchmark")

	// Both policies must have OCI layout in cache
	for _, pid := range []string{"nist-800-53-r5", "cis-benchmark"} {
		storePath := filepath.Join(cacheDir(homeDir), "policies", pid)
		assert.DirExists(t, storePath, "%s cache dir must exist", pid)
		assert.FileExists(t, filepath.Join(storePath, "oci-layout"), "%s must have oci-layout", pid)
	}
}

// TestE2E_ScanDefaultFormat verifies scan without --format produces only EvaluationLog.
func TestE2E_ScanDefaultFormat(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	runComplytime(t, binary, workDir, env, "get")

	out := runComplytime(t, binary, workDir, env,
		"scan", "--policy-id", testPolicyID)
	t.Log(out)
	assert.Contains(t, out, "requirements:")

	outDir := filepath.Join(workDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
	assertOutputFile(t, outDir, "evaluation-log-", ".yaml")

	// Verify no formatted report files exist
	entries, err := os.ReadDir(outDir)
	require.NoError(t, err)
	for _, e := range entries {
		name := e.Name()
		assert.False(t, strings.HasPrefix(name, "assessment-results-"),
			"OSCAL output must not exist without --format oscal")
		assert.False(t, strings.HasPrefix(name, "report-"),
			"Markdown output must not exist without --format pretty")
	}
}

// TestE2E_ScanTargetArg verifies the target positional argument scopes scans
// to a single target and that policy inference works for single-policy targets.
func TestE2E_ScanTargetArg(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	env := buildEnv(homeDir)

	// Multi-target config: two targets referencing the same policy.
	configYAML := fmt.Sprintf(`policies:
  - url: %s/nist-800-53-r5
    id: nist-800-53-r5
targets:
  - id: prod
    policies:
      - nist-800-53-r5
    variables:
      env: production
  - id: staging
    policies:
      - nist-800-53-r5
    variables:
      env: staging
`, srv.URL)
	configDir := filepath.Join(workDir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(configYAML), 0644))

	runComplytime(t, binary, workDir, env, "get")

	// Subtest: scan with target and --policy-id
	t.Run("target_with_policy_id", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-target-policy")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "prod", "--policy-id", testPolicyID)
		t.Log(out)
		assert.Contains(t, out, "requirements:", "scan must complete with requirements summary")
		// Verify evaluation log was produced
		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
	})

	// Subtest: scan with target only (policy inferred from single-policy target)
	t.Run("target_inferred_policy", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-target-inferred")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "staging")
		t.Log(out)
		assert.Contains(t, out, "requirements:", "scan must complete with requirements summary")
		// Verify evaluation log was produced
		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
	})

	// Subtest: scan with nonexistent target produces error
	t.Run("target_not_found", func(t *testing.T) {
		cmd := exec.Command(binary, "scan", "nonexistent")
		cmd.Dir = workDir
		cmd.Env = env
		output, err := cmd.CombinedOutput()
		require.Error(t, err, "nonexistent target must produce error")
		assert.Contains(t, string(output), "not found")
		assert.Contains(t, string(output), "prod")
		assert.Contains(t, string(output), "staging")
	})

	// Subtest: scan with no args and no --policy-id produces error
	t.Run("no_args_no_policy", func(t *testing.T) {
		cmd := exec.Command(binary, "scan")
		cmd.Dir = workDir
		cmd.Env = env
		output, err := cmd.CombinedOutput()
		require.Error(t, err, "scan with no args must produce error")
		assert.Contains(t, string(output), "specify a target or --policy-id")
	})
}

// TestE2E_ScanMultiFormat verifies that multiple --format values produce all
// requested reports in a single invocation.
func TestE2E_ScanMultiFormat(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	runComplytime(t, binary, workDir, env, "get")

	t.Run("comma_separated", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-multi")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "oscal,sarif")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		assertOutputFile(t, evalDir, "assessment-results-", ".json")
		assertOutputFile(t, evalDir, "scan-", ".json")
	})

	t.Run("format_all", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-all")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "all")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		assertOutputFile(t, evalDir, "assessment-results-", ".json")
		assertOutputFile(t, evalDir, "report-", ".md")
		assertOutputFile(t, evalDir, "scan-", ".json")
	})

	t.Run("repeated_flag", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-repeated")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID,
			"--format", "oscal", "--format", "sarif")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		assertOutputFile(t, evalDir, "assessment-results-", ".json")
		assertOutputFile(t, evalDir, "scan-", ".json")

		// Verify unrequested Markdown format was not produced
		entries, err := os.ReadDir(evalDir)
		require.NoError(t, err)
		for _, e := range entries {
			assert.False(t, strings.HasPrefix(e.Name(), "report-"),
				"Markdown output must not exist when only oscal+sarif requested")
		}
	})

	t.Run("single_format_backward_compat", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-single")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", testPolicyID, "--format", "oscal")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		assertOutputFile(t, evalDir, "assessment-results-", ".json")

		// Verify no other format files exist
		entries, err := os.ReadDir(evalDir)
		require.NoError(t, err)
		for _, e := range entries {
			name := e.Name()
			assert.False(t, strings.HasPrefix(name, "report-"),
				"Markdown output must not exist when only oscal requested")
			assert.False(t, strings.HasPrefix(name, "scan-"),
				"SARIF output must not exist when only oscal requested")
		}
	})
}

// TestE2E_InvalidFormat verifies invalid scan format is rejected.
func TestE2E_InvalidFormat(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	runComplytime(t, binary, workDir, env, "get")

	cmd := exec.Command(binary,
		"scan", "--policy-id", testPolicyID, "--format", "pdf")
	cmd.Dir = workDir
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	assert.Error(t, err, "invalid format must produce error")
	assert.Contains(t, string(output), "invalid format")
}

// TestE2E_MissingPolicy verifies scan fails when policy is not cached.
func TestE2E_MissingPolicy(t *testing.T) {
	binary := locateBinary(t)

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	env := buildEnv(homeDir)

	configYAML := `policies:
  - url: http://localhost:1/nonexistent-policy
    id: nonexistent-policy
targets:
  - id: test-target
    policies:
      - nonexistent-policy
    variables:
      env: test
`
	configDir := filepath.Join(workDir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(configYAML), 0644))

	cmd := exec.Command(binary, "scan", "--policy-id", "nonexistent-policy")
	cmd.Dir = workDir
	cmd.Env = env
	output, err := cmd.CombinedOutput()
	assert.Error(t, err, "scan for uncached policy must fail")
	assert.Contains(t, string(output), "not in cache")
}

// TestE2E_MockRegistryOCICompliance verifies the mock registry serves valid OCI responses.
func TestE2E_MockRegistryOCICompliance(t *testing.T) {
	srv := startMockRegistry(t)
	defer srv.Close()

	t.Run("v2_endpoint", func(t *testing.T) {
		resp, err := srv.Client().Get(srv.URL + "/v2/")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Equal(t, "registry/2.0", resp.Header.Get("Docker-Distribution-API-Version"))
	})

	t.Run("catalog_endpoint", func(t *testing.T) {
		resp, err := srv.Client().Get(srv.URL + "/v2/_catalog")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)

		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		repos, ok := body["repositories"].([]interface{})
		require.True(t, ok, "response must contain repositories array")
		assert.GreaterOrEqual(t, len(repos), 2, "must serve at least 2 repositories")
	})

	t.Run("tags_list", func(t *testing.T) {
		resp, err := srv.Client().Get(srv.URL + "/v2/nist-800-53-r5/tags/list")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)

		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		tags, ok := body["tags"].([]interface{})
		require.True(t, ok)
		assert.GreaterOrEqual(t, len(tags), 1, "policy must have at least one tag")
	})

	t.Run("manifest_fetch", func(t *testing.T) {
		resp, err := srv.Client().Get(srv.URL + "/v2/nist-800-53-r5/manifests/latest")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Equal(t, "application/vnd.oci.image.manifest.v1+json", resp.Header.Get("Content-Type"))
		assert.NotEmpty(t, resp.Header.Get("Docker-Content-Digest"))

		var manifest map[string]interface{}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&manifest))
		assert.Equal(t, float64(2), manifest["schemaVersion"])
		layers, ok := manifest["layers"].([]interface{})
		require.True(t, ok, "manifest must have layers")
		assert.GreaterOrEqual(t, len(layers), 2, "nist policy must have catalog + policy layers")
	})

	t.Run("nonexistent_repo", func(t *testing.T) {
		resp, err := srv.Client().Get(srv.URL + "/v2/does-not-exist/manifests/latest")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, 404, resp.StatusCode)
	})
}

// TestE2E_MockPluginDescribe verifies the test provider binary responds to Describe.
func TestE2E_MockPluginDescribe(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	// Fetch policy first so generate has content
	runComplytime(t, binary, workDir, env, "get")

	// Generate dispatches to the test provider via Describe + Generate RPCs
	out := runComplytime(t, binary, workDir, env,
		"generate", "--policy-id", testPolicyID)
	t.Log(out)
	assert.Contains(t, out, "Generation completed.")
	assert.NotContains(t, out, "Describe failed",
		"test provider must pass describe")
}

// TestE2E_Help verifies basic help output structure.
func TestE2E_Help(t *testing.T) {
	binary := locateBinary(t)
	cmd := exec.Command(binary, "--help")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err)

	out := string(output)
	for _, expected := range []string{
		"Usage:",
		"Available Commands:",
		"Flags:",
		"complyctl [command]",
	} {
		assert.Contains(t, out, expected, "help output must contain %q", expected)
	}
}

// TestE2E_Version verifies the version command produces output.
func TestE2E_Version(t *testing.T) {
	binary := locateBinary(t)
	cmd := exec.Command(binary, "version")
	output, err := cmd.CombinedOutput()
	require.NoError(t, err)
	assert.NotEmpty(t, string(output), "version output must not be empty")
}

// TestE2E_NestedPolicyID exercises the full workflow with a slashed policy ID
// (e.g., "policies/nist-800-53-r5") matching the standalone mock-oci-registry format.
// Validates that cache listing, output filenames, and provider routing all handle
// the "/" correctly.
func TestE2E_NestedPolicyID(t *testing.T) {
	nestedID := "policies/nist-800-53-r5"

	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, nestedID)
	env := buildEnv(homeDir)

	// get
	t.Run("get", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env, "get")
		t.Log(out)
		assert.Contains(t, out, "Synchronization completed.")

		storePath := filepath.Join(cacheDir(homeDir), "policies", "policies", "nist-800-53-r5")
		assert.DirExists(t, storePath, "nested cache directory must exist")
		assert.FileExists(t, filepath.Join(storePath, "oci-layout"))
	})

	// list — must not say "(not cached)"
	t.Run("list", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env, "list")
		t.Log(out)
		assert.Contains(t, out, "nist-800-53-r5")
		assert.NotContains(t, out, "(not cached)",
			"cached nested policy must not show as uncached")
	})

	// generate
	t.Run("generate", func(t *testing.T) {
		out := runComplytime(t, binary, workDir, env,
			"generate", "--policy-id", nestedID)
		t.Log(out)
		assert.Contains(t, out, "Generation completed.")
	})

	// scan — output files must use sanitized filename (no "/" in filename)
	t.Run("scan_oscal", func(t *testing.T) {
		scanDir := filepath.Join(workDir, "scan-nested")
		require.NoError(t, os.MkdirAll(scanDir, 0755))
		copyWorkspaceConfig(t, workDir, scanDir)

		out := runComplytime(t, binary, scanDir, env,
			"scan", "--policy-id", nestedID, "--format", "oscal")
		t.Log(out)
		assert.Contains(t, out, "requirements:")

		evalDir := filepath.Join(scanDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
		evalLog := assertOutputFile(t, evalDir, "evaluation-log-", ".yaml")
		oscalFile := assertOutputFile(t, evalDir, "assessment-results-", ".json")

		// Filenames must be flat (no intermediate directories from slashed IDs)
		assert.Equal(t, evalDir, filepath.Dir(evalLog),
			"evaluation log must be directly in output dir, not nested")
		assert.Equal(t, evalDir, filepath.Dir(oscalFile),
			"OSCAL file must be directly in scan output dir, not nested")
	})
}

// TODO(#606): Add container-based scan test once a real provider
// (OpenSCAP, Ampel) is available in the test suite. Current test
// provider is mock-only and cannot validate real container scans.

// TestE2E_ListFilterByPolicyID verifies the --policy-id filter on list.
func TestE2E_ListFilterByPolicyID(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	env := buildEnv(homeDir)

	configYAML := fmt.Sprintf(`policies:
  - url: %s/nist-800-53-r5
    id: nist-800-53-r5
  - url: %s/cis-benchmark
    id: cis-benchmark
targets:
  - id: filter-target
    policies:
      - nist-800-53-r5
      - cis-benchmark
    variables:
      env: test
`, srv.URL, srv.URL)
	configDir := filepath.Join(workDir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(configYAML), 0644))

	runComplytime(t, binary, workDir, env, "get")

	out := runComplytime(t, binary, workDir, env,
		"list", "--policy-id", "cis-benchmark")
	t.Log(out)
	assert.Contains(t, out, "cis-benchmark")
	assert.NotContains(t, out, "nist-800-53-r5",
		"filter must exclude non-matching policies")
}

// TestE2E_GetSkipVerify verifies that the --skip-verify flag is accepted
// and policies are synced without verification errors.
func TestE2E_GetSkipVerify(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	out := runComplytime(t, binary, workDir, env, "get", "--skip-verify")
	t.Log(out)
	assert.Contains(t, out, "Synchronization completed.",
		"get --skip-verify must succeed without verification configured")
}

// TestE2E_ListVerifiedColumn verifies that complyctl list includes a VERIFIED
// column header in its output.
func TestE2E_ListVerifiedColumn(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, srv.URL, testPolicyID)
	env := buildEnv(homeDir)

	// Sync first so list has data
	runComplytime(t, binary, workDir, env, "get")

	out := runComplytime(t, binary, workDir, env, "list")
	t.Log(out)
	assert.Contains(t, out, "VERIFIED", "list output must include VERIFIED column header")
	assert.Contains(t, out, testPolicyID)
}

// TestE2E_DuplicateComplypackEvaluatorID verifies that complyctl get exits
// non-zero when two complypack entries resolve to the same evaluator-id.
// Covers FR-001 and FR-002 from the reject-duplicate-evaluator-id spec.
func TestE2E_DuplicateComplypackEvaluatorID(t *testing.T) {
	binary := locateBinary(t)
	srv := startMockRegistry(t)
	defer srv.Close()

	homeDir := t.TempDir()
	workDir := t.TempDir()
	env := buildEnv(homeDir)

	// Configure two complypacks that both resolve to evaluator-id "opa".
	configYAML := fmt.Sprintf(`policies:
  - url: %s/nist-800-53-r5
    id: nist-800-53-r5
complypacks:
  - url: %s/complypacks/opa-a
  - url: %s/complypacks/opa-b
targets:
  - id: e2e-target
    policies:
      - nist-800-53-r5
    variables:
      env: test
`, srv.URL, srv.URL, srv.URL)
	configDir := filepath.Join(workDir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(configYAML), 0644))

	cmd := exec.Command(binary, "get")
	cmd.Dir = workDir
	cmd.Env = env
	output, err := cmd.CombinedOutput()

	require.Error(t, err, "get must fail when two complypacks share the same evaluator-id")
	outStr := string(output)
	t.Log(outStr)
	assert.Contains(t, outStr, `duplicate evaluator-id "opa"`,
		"error must identify the conflicting evaluator-id")
	assert.Contains(t, outStr, "complypacks/opa-a",
		"error must list the first conflicting repository")
	assert.Contains(t, outStr, "complypacks/opa-b",
		"error must list the second conflicting repository")
	assert.Contains(t, outStr, "remove one of the conflicting entries",
		"error must suggest remediation")
}
