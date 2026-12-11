// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/provider"
)

const entrypointTestEnv = "COMPLYCTL_TEST_ACTUAL_ENTRYPOINT"

func TestMain(m *testing.M) {
	if os.Getenv(entrypointTestEnv) == "1" {
		main() // Exercise the real executable's two error sinks, not fake Cobra handling.
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestMain_CleanupDiagnosticsHaveOneOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("subprocess entrypoint regression")
	}
	workspace := t.TempDir()
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	require.NoError(t, err)
	supportErr := access.CheckCleanupSupport()
	require.NoError(t, access.Close())
	if errors.Is(supportErr, workspacecoord.ErrUnsupportedFilesystem) {
		t.Skipf("cleanup facility unavailable: %v", supportErr)
	}
	require.NoError(t, supportErr)
	dir := filepath.Join(workspace, ".complytime", "scan")
	eval := output.NewEvaluator("failed", "target", "", nil, nil, nil, nil)
	log, err := eval.Write(dir, "json")
	require.NoError(t, err)
	markdown := output.NewMarkdown("failed", eval.GemaraLog())
	markdown.SetEmbedEvaluationLog(log)
	md, err := markdown.Write(dir)
	require.NoError(t, err)
	beforeLog, err := os.ReadFile(log)
	require.NoError(t, err)
	unit := filepath.Join(".complytime", "ampel", "results", "success", "evaluation-20200101T000000Z-0123456789abcdef0123456789abcdef")
	orphan := filepath.Join(".complytime", "opa", "results", "orphan", "evaluation-20200101T000000Z-0123456789abcdef0123456789abcdef")
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, unit), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, orphan), 0o700))
	coordinate := filepath.Join(unit, "proof.json")
	require.NoError(t, os.WriteFile(filepath.Join(workspace, coordinate), []byte("evidence"), 0o600))
	success := output.NewLegacyEvaluator("successful", "target", "", nil, nil, nil,
		[]gemara.MappingReference{{Id: "retained", Title: "Retained evidence", Version: "1"}})

	success.AddTarget([]provider.AssessmentLog{{RequirementID: "requirement",
		Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
		Evidence: []provider.Evidence{{ID: "proof", Source: &provider.EvidenceSource{
			ReferenceID: "retained", Coordinate: coordinate}}}}})
	_, err = success.Write(dir, "json")
	require.NoError(t, err)
	for _, format := range []string{"human", "text", "json"} {
		for _, verbose := range []bool{false, true} {
			exe, err := os.Executable()
			require.NoError(t, err)
			args := []string{"clean", "--workspace", workspace, "--older-than", "30d", "--dry-run", "--format", format}
			if verbose {
				args = append(args, "--verbose")
			}
			cmd := exec.Command(exe, args...)
			cmd.Env = append(os.Environ(), entrypointTestEnv+"=1", "HOME="+t.TempDir())
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			var exit *exec.ExitError
			require.ErrorAs(t, cmd.Run(), &exit)
			assert.Equal(t, 1, exit.ExitCode())
			assert.Empty(t, stderr.String(), "main must not log or print the already rendered graph")
			if format == "json" {
				decoder := json.NewDecoder(&stdout)
				var wire map[string]json.RawMessage
				require.NoError(t, decoder.Decode(&wire))
				assert.Equal(t, "1", string(wire["schema_version"]))
				assert.NotEqual(t, "null", string(wire["error"]))
				var extra any
				assert.ErrorIs(t, decoder.Decode(&extra), io.EOF)
			} else {
				if format == "human" {
					assert.Equal(t, 1, strings.Count(stdout.String(), "❌"))
					assert.NotContains(t, stdout.String(), "✅")
				} else {
					assert.NotContains(t, stdout.String(), "❌")
				}
				for _, path := range []string{log, md} {
					relative, err := filepath.Rel(workspace, path)
					require.NoError(t, err)
					assert.Equal(t, 1, strings.Count(stdout.String(), relative))
				}
				assert.Equal(t, 1, strings.Count(stdout.String(), "report has no establishable evaluation age"))
				assert.Contains(t, stdout.String(), "[FAIL]")
			}
		}
	}
	after, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, beforeLog, after)
	assert.DirExists(t, filepath.Join(workspace, orphan))
	proof, err := os.ReadFile(filepath.Join(workspace, coordinate))
	require.NoError(t, err)
	assert.Equal(t, "evidence", string(proof))
}

func TestMain_HumanEarlyFailuresHaveOneStderrOwner(t *testing.T) {
	for _, args := range [][]string{nil, {"--format=human", "--unknown"}, {"--format=human", "--older-than", "0d"},
		{"--format=human", "--older-than", "30d", "--workspace", "absent"}} {
		exe, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.Command(exe, append([]string{"clean"}, args...)...)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), entrypointTestEnv+"=1", "HOME="+t.TempDir(), "NO_COLOR=")
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		var exit *exec.ExitError
		require.ErrorAs(t, cmd.Run(), &exit)
		assert.Equal(t, 1, exit.ExitCode())
		assert.Empty(t, out.String())
		assert.Equal(t, 1, strings.Count(stderr.String(), "❌"), stderr.String())
		assert.NotContains(t, stderr.String(), "✅")
		assert.NotContains(t, stderr.String(), "Error:", "main must not repeat a successfully rendered early failure")
	}
}

func TestMain_UnrenderedErrorsAreNotSuppressed(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(exe, "clean", "--older-than", "30d", "--format", "invalid")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), entrypointTestEnv+"=1", "HOME="+t.TempDir())
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	require.ErrorAs(t, cmd.Run(), &exit)
	assert.Equal(t, 1, exit.ExitCode())
	assert.Empty(t, stdout.String())
	assert.Contains(t, stderr.String(), "invalid clean format")
}
