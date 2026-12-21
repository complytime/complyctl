// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestLockWorkspaceGeneration_WaitsForReaderAndHonorsCancellation(t *testing.T) {
	workspace := t.TempDir()
	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	t.Cleanup(func() {
		if unlock != nil {
			unlock()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = lockWorkspaceGeneration(ctx, workspace)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	unlock()
	unlock = nil
	nextUnlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	nextUnlock()
}

func TestLockWorkspaceGeneration_ReportsWaiting(t *testing.T) {
	workspace := t.TempDir()
	unlock, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	defer unlock()
	original := os.Stderr
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = writer
	t.Cleanup(func() { os.Stderr = original })

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = lockWorkspaceGeneration(ctx, workspace)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, writer.Close())
	output, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	assert.Contains(t, string(output), "Waiting for generation lock")
	assert.Contains(t, string(output), workspace)
	assert.Equal(t, 1, strings.Count(string(output), "Waiting for generation lock"))
}

func TestAcquireGenerationProcessGate_CancellationAndRelease(t *testing.T) {
	gate := make(chan struct{}, 1)
	release, err := acquireGenerationProcessGate(context.Background(), gate)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = acquireGenerationProcessGate(ctx, gate)
	require.ErrorIs(t, err, context.Canceled)

	release()
	releaseAgain, err := acquireGenerationProcessGate(context.Background(), gate)
	require.NoError(t, err)
	releaseAgain()
}

func TestLockWorkspaceGeneration_ExcludesOtherProcess(t *testing.T) {
	const busyEnv = "COMPLYCTL_TEST_GENERATION_LOCK_BUSY"
	if busy := os.Getenv(busyEnv); busy != "" {
		workspace, err := os.Getwd()
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		release, err := lockWorkspaceGeneration(ctx, workspace)
		if busy == "1" {
			require.ErrorIs(t, err, context.DeadlineExceeded)
			return
		}
		require.NoError(t, err)
		release()
		return
	}

	workspace := t.TempDir()
	release, err := lockWorkspaceGeneration(context.Background(), workspace)
	require.NoError(t, err)
	t.Cleanup(func() {
		if release != nil {
			release()
		}
	})

	runChild := func(busy string) {
		t.Helper()
		executable, err := os.Executable()
		require.NoError(t, err)
		cmd := exec.Command(executable, "-test.run=^TestLockWorkspaceGeneration_ExcludesOtherProcess$")
		cmd.Dir = workspace
		cmd.Env = append(os.Environ(), busyEnv+"="+busy)
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", output)
	}
	runChild("1")
	release()
	release = nil
	runChild("0")
}

func TestGenerateForAllTargets_PartialWriteInvalidatesSharedState(t *testing.T) {
	workspace := t.TempDir()
	for name, evaluators := range map[string][]string{
		"current": {"opa"}, "other": {"opa", "ampel"}, "unrelated": {"ampel"},
	} {
		state := policy.NewGenerationState(name, cachetest.DigestA, cachetest.DigestB,
			evaluators, nil)
		require.NoError(t, policy.SaveGenerationState(workspace, name, state))
	}
	evidence := filepath.Join(workspace, complytime.WorkspaceDir, "opa", "results", "retained")
	require.NoError(t, os.MkdirAll(filepath.Dir(evidence), 0750))
	require.NoError(t, os.WriteFile(evidence, []byte("previous result"), 0600))

	failure := errors.New("provider failed after writing its first target")
	router := &failingGenerationRouter{generate: func(target map[string]string) error {
		if target["target"] == "first" {
			return os.WriteFile(filepath.Join(filepath.Dir(evidence), "new-config"), nil, 0600)
		}
		return failure
	}}
	_, err := generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{
			{ID: "first", Variables: map[string]string{"target": "first"}},
			{ID: "second", Variables: map[string]string{"target": "second"}},
		}, complytime.WithWorkspaceVar(nil, workspace))
	require.ErrorIs(t, err, failure)
	for _, name := range []string{"current", "other"} {
		state, err := policy.LoadGenerationState(workspace, name)
		require.NoError(t, err)
		assert.Nil(t, state, name)
	}
	state, err := policy.LoadGenerationState(workspace, "unrelated")
	require.NoError(t, err)
	require.NotNil(t, state)
	assert.Equal(t, []string{"ampel"}, state.EvaluatorIDs)
	assert.FileExists(t, filepath.Join(filepath.Dir(evidence), "new-config"))
	assert.FileExists(t, evidence)
}

func TestGenerateForAllTargets_RejectsUnidentifiableGenerationState(t *testing.T) {
	workspace := t.TempDir()
	generationDir := filepath.Join(workspace, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(generationDir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(generationDir, "unknown.json"), []byte("{"), 0o600))
	calls := 0
	router := &failingGenerationRouter{generate: func(map[string]string) error {
		calls++
		return nil
	}}

	_, err := generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{{ID: "target"}}, complytime.WithWorkspaceVar(nil, workspace))
	require.ErrorContains(t, err, "unknown.json")
	assert.Zero(t, calls, "uncertain generation state must block provider writes")
}

func TestGenerateForAllTargets_RejectsUnknownEvaluatorOwnership(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "other-policy.json"), []byte(`{}`), 0o600))
	calls := 0
	router := &failingGenerationRouter{generate: func(map[string]string) error {
		calls++
		return nil
	}}
	_, err := generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{{ID: "target"}}, complytime.WithWorkspaceVar(nil, workspace))
	require.ErrorContains(t, err, "evaluator ownership")
	assert.ErrorContains(t, err, "pause workspace activity")
	assert.ErrorContains(t, err, "docs/EVIDENCE.md#coordinated-operations")
	assert.Zero(t, calls)
	assert.FileExists(t, filepath.Join(dir, "other-policy.json"))
}

func TestGenerateForAllTargets_RejectsOversizedGenerationState(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	path := filepath.Join(dir, "other-policy.json")
	file, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, file.Truncate(8<<20+1))
	require.NoError(t, file.Close())
	calls := 0
	router := &failingGenerationRouter{generate: func(map[string]string) error {
		calls++
		return nil
	}}
	_, err = generateForAllTargets(context.Background(), t.TempDir(), t.TempDir(), router,
		map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}},
		[]complytime.TargetConfig{{ID: "target"}}, complytime.WithWorkspaceVar(nil, workspace))
	require.ErrorContains(t, err, "exceeds")
	assert.Zero(t, calls)
	assert.FileExists(t, path)
}

type failingGenerationRouter struct {
	generate func(map[string]string) error
}

func (r *failingGenerationRouter) GetProvider(string) (*provider.LoadedProvider, error) {
	return &provider.LoadedProvider{}, nil
}

func (r *failingGenerationRouter) ListProviders() []*provider.LoadedProvider {
	return nil
}

func (r *failingGenerationRouter) RouteGenerate(
	_ context.Context, _ string, _, target map[string]string,
	_ []provider.AssessmentConfiguration, _ string,
) error {
	return r.generate(target)
}
