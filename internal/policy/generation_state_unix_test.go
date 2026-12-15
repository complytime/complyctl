// SPDX-License-Identifier: Apache-2.0

//go:build unix

package policy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/complytime/complyctl/internal/complytime"
)

func TestInvalidateForEvaluator_RejectsFIFOWithoutBlocking(t *testing.T) {
	baseDir := t.TempDir()
	dir := filepath.Join(baseDir, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	path := filepath.Join(dir, "blocked.json")
	require.NoError(t, unix.Mkfifo(path, 0o600))

	done := make(chan error, 1)
	go func() {
		_, err := InvalidateForEvaluator(baseDir, "opa")
		done <- err
	}()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(time.Second):
		writer, err := os.OpenFile(path, os.O_WRONLY|unix.O_NONBLOCK, 0)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		t.Logf("unblocked generation-state inspection: %v", <-done)
		t.Fatal("generation-state inspection blocked on FIFO")
	}
	info, err := os.Lstat(path)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeNamedPipe)
}

func TestInvalidateForEvaluator_RejectsSymlinkedDirectories(t *testing.T) {
	for _, test := range []struct {
		name string
		link string
	}{
		{"generation root", "generation"},
		{"nested directory", filepath.Join("generation", "nested")},
	} {
		t.Run(test.name, func(t *testing.T) {
			baseDir, outside := t.TempDir(), t.TempDir()
			workspaceDir := filepath.Join(baseDir, complytime.WorkspaceDir)
			link := filepath.Join(workspaceDir, test.link)
			require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o750))
			require.NoError(t, os.Symlink(outside, link))
			for _, name := range []string{"first.json", "second.json"} {
				require.NoError(t, os.WriteFile(filepath.Join(outside, name),
					[]byte(`{"evaluator_ids":["opa"]}`), 0o600))
			}
			_, err := InvalidateForEvaluator(baseDir, "opa")
			require.Error(t, err)
			assert.FileExists(t, filepath.Join(outside, "first.json"))
			assert.FileExists(t, filepath.Join(outside, "second.json"))
		})
	}
}

func TestInvalidateForEvaluator_EscapesUnsafeWarningPaths(t *testing.T) {
	baseDir := t.TempDir()
	dir := filepath.Join(baseDir, complytime.WorkspaceDir, "generation")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad\x1b[31m\n.json"), []byte("{"), 0o600))
	warnings, err := InvalidateForEvaluator(baseDir, "opa")
	require.NoError(t, err)
	require.Len(t, warnings, 1)
	assert.NotContains(t, warnings[0], "\x1b")
	assert.NotContains(t, warnings[0], "\n")
	assert.Contains(t, warnings[0], `\x1b`)
	assert.Contains(t, warnings[0], `\n`)
}
