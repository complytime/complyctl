// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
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
	env := append(buildEnv(homeDir), "XDG_DATA_HOME="+filepath.Join(homeDir, ".local", "share"))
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

	selected := scan("json", "-c", "AC-2, AC-2", "--control-id", "AC-3")
	require.Len(t, selected, 1)
	assert.Equal(t, "AC-2", selected[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, selected[0].Result)

	selectedYAML := scan("yaml", "-c", "AC-2", "-c", "AC-3")
	require.Len(t, selectedYAML, 1)
	assert.Equal(t, "AC-2", selectedYAML[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, selectedYAML[0].Result)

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
		cmd := exec.Command(binary, "scan", "e2e-target", "--log-format", format, "-c", "AC-3")
		cmd.Dir, cmd.Env = workDir, env
		out, err := cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "no assessment plans matched")
		assert.NotContains(t, string(out), "Evaluation log written:")
	}
	entries, err := os.ReadDir(scanDir)
	require.NoError(t, err)
	assert.Empty(t, entries)

	for _, ids := range []string{"AC-2,UNKNOWN", "AC-2,", ""} {
		cmd := exec.Command(binary, "scan", "e2e-target", "--control-id", ids)
		cmd.Dir, cmd.Env = workDir, env
		out, err := cmd.CombinedOutput()
		require.Error(t, err)
		assert.Contains(t, string(out), "control-id")
		assert.NotContains(t, string(out), "no providers found")
		assert.NotContains(t, string(out), "Evaluation log written:")
	}
}
