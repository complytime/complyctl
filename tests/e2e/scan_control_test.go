// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
)

func TestE2E_ScanControlFilter(t *testing.T) {
	binary := locateBinary(t)
	registry := startMockRegistry(t)
	defer registry.Close()

	homeDir, workDir := t.TempDir(), t.TempDir()
	installTestPlugin(t, homeDir)
	writeWorkspaceConfig(t, workDir, registry.URL, testPolicyID)
	tracePath := filepath.Join(workDir, "provider-scope.jsonl")
	env := append(buildEnv(homeDir), "XDG_DATA_HOME="+filepath.Join(homeDir, ".local", "share"),
		"COMPLYCTL_TEST_SCOPE_TRACE="+workDir)
	runComplytime(t, binary, workDir, env, "get")

	scanDir := filepath.Join(workDir, complytime.WorkspaceDir, "scan")
	scan := func(format string, flags ...string) []gemara.ControlEvaluation {
		t.Helper()
		args := append([]string{"scan", "e2e-target", "--log-format", format}, flags...)
		runComplytime(t, binary, workDir, env, args...)
		logPath := assertOutputFile(t, scanDir, "evaluation-log-", "."+format)
		content, err := os.ReadFile(logPath)
		require.NoError(t, err)
		require.NoError(t, os.Remove(logPath))
		var log struct {
			Evaluations []gemara.ControlEvaluation `yaml:"evaluations"`
		}
		require.NoError(t, yaml.Unmarshal(content, &log))
		return log.Evaluations
	}

	selected := scan("json", "--include-control", "AC-2")
	require.Len(t, selected, 1)
	assert.Equal(t, "AC-2", selected[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, selected[0].Result)

	selectedYAML := scan("yaml", "--include-control", "AC-2, AC-2", "--include-control", "AC-3")
	require.Len(t, selectedYAML, 1)
	assert.Equal(t, "AC-2", selectedYAML[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, selectedYAML[0].Result)

	multiple := scan("json", "--include-control", "AC-1,AC-2")
	require.Len(t, multiple, 2)
	assert.Equal(t, "AC-1", multiple[0].Control.EntryId)
	assert.Equal(t, "AC-2", multiple[1].Control.EntryId)

	excluded := scan("json", "--exclude-control", "AC-1")
	require.Len(t, excluded, 2)
	assert.Equal(t, "AC-2", excluded[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, excluded[0].Result)
	assert.Equal(t, "AC-1", excluded[1].Control.EntryId)
	assert.Equal(t, gemara.NotRun, excluded[1].Result)
	assert.Contains(t, excluded[1].Message, "excluded")
	trace, err := os.ReadFile(tracePath)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(trace)), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	for index, method := range []string{"generate", "scan"} {
		var event struct {
			Method string   `json:"method"`
			IDs    []string `json:"ids"`
		}
		require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-2+index]), &event))
		assert.Equal(t, method, event.Method)
		assert.Equal(t, []string{"AC-2-impl"}, event.IDs,
			"excluded AC-1 must not reach provider execution")
	}

	excludedYAML := scan("yaml", "--exclude-control", "AC-1,AC-3", "--exclude-control", "AC-1")
	require.Len(t, excludedYAML, 2)
	assert.Equal(t, "AC-2", excludedYAML[0].Control.EntryId)
	assert.Equal(t, "AC-1", excludedYAML[1].Control.EntryId)
	assert.Equal(t, gemara.NotRun, excludedYAML[1].Result)

	state, err := policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	require.NotNil(t, state)
	assert.NotEmpty(t, state.RequirementScope)
	full := scan("yaml")
	require.Len(t, full, 2)
	assert.Equal(t, "AC-1", full[0].Control.EntryId)
	assert.Equal(t, "AC-2", full[1].Control.EntryId)
	state, err = policy.LoadGenerationState(workDir, testPolicyID)
	require.NoError(t, err)
	require.NotNil(t, state)
	assert.Empty(t, state.RequirementScope)

	require.NoError(t, os.Remove(filepath.Join(dataDir(homeDir), "providers", "complyctl-provider-test")))
	for _, format := range []string{"yaml", "json"} {
		cmd := exec.Command(binary, "scan", "e2e-target", "--log-format", format, "--include-control", "AC-3")
		cmd.Dir, cmd.Env = workDir, env
		out, err := cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "no assessment plans matched")
		assert.NotContains(t, string(out), "Evaluation log written:")

		cmd = exec.Command(binary, "scan", "e2e-target", "--log-format", format,
			"--exclude-control", "AC-1,AC-2")
		cmd.Dir, cmd.Env = workDir, env
		out, err = cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "no assessment plans matched")
		assert.NotContains(t, string(out), "Evaluation log written:")
	}
	entries, err := os.ReadDir(scanDir)
	require.NoError(t, err)
	assert.Empty(t, entries)

	for _, ids := range []string{"AC-2,UNKNOWN", "AC-2,", ""} {
		cmd := exec.Command(binary, "scan", "e2e-target", "--include-control", ids)
		cmd.Dir, cmd.Env = workDir, env
		out, err := cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "--include-control")
		if ids == "AC-2,UNKNOWN" {
			assert.Contains(t, string(out), "available controls: AC-1, AC-2, AC-3")
		}
		assert.NotContains(t, string(out), "no providers found")
		assert.NotContains(t, string(out), "Evaluation log written:")
	}

	for _, ids := range []string{"AC-1,UNKNOWN", "AC-1,", ""} {
		cmd := exec.Command(binary, "scan", "e2e-target", "--exclude-control", ids)
		cmd.Dir, cmd.Env = workDir, env
		out, err := cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "--exclude-control")
		if ids == "AC-1,UNKNOWN" {
			assert.Contains(t, string(out), "available controls: AC-1, AC-2, AC-3")
		}
		assert.NotContains(t, string(out), "no providers found")
		assert.NotContains(t, string(out), "Evaluation log written:")
	}

	cmd := exec.Command(binary, "scan", "e2e-target", "--include-control", "AC-2", "--exclude-control", "AC-1")
	cmd.Dir, cmd.Env = workDir, env
	out, err := cmd.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "--include-control")
	assert.Contains(t, string(out), "--exclude-control")
	assert.NotContains(t, string(out), "no providers found")
}
