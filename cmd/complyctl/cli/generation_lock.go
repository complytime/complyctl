// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

const generationLockRetry = 25 * time.Millisecond

// Keep the lock file in place so competing commands always lock the same file.
func lockWorkspaceGeneration(ctx context.Context, baseDir string) (func(), error) {
	releaseLocal, err := acquireLocalGenerationLock(ctx)
	if err != nil {
		return nil, err
	}
	file, err := openWorkspaceGenerationLock(baseDir)
	if err != nil {
		releaseLocal()
		return nil, err
	}
	release := func() {
		if err := file.Close(); err != nil {
			logger.Warn("Failed to close workspace generation lock", "error", err)
		}
		releaseLocal()
	}
	ticker := time.NewTicker(generationLockRetry)
	defer ticker.Stop()
	notified := false
	for ctx.Err() == nil {
		locked, err := tryGenerationLock(file)
		if err != nil {
			release()
			return nil, fmt.Errorf("acquire workspace generation lock: %w", err)
		}
		if locked {
			return release, nil
		}
		if !notified {
			fmt.Fprintln(os.Stderr, "Waiting for workspace generation lock...")
			notified = true
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	release()
	return nil, fmt.Errorf("waiting for workspace generation lock: %w", ctx.Err())
}

// Open an existing lock without mutating the workspace. Guard creation against
// concurrent exclusive operations, then release access before waiting.
func openWorkspaceGenerationLock(baseDir string) (file *os.File, err error) {
	dir := filepath.Join(baseDir, complytime.WorkspaceDir)
	path := filepath.Join(dir, "generation.lock")
	file, err = os.OpenFile(path, os.O_RDWR, 0o600)
	if err == nil {
		return file, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("open workspace generation lock: %w", err)
	}

	access, err := acquireCommandAccess(baseDir, workspacecoord.Shared)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, closeCommandAccess(access))
		if err != nil && file != nil {
			err = errors.Join(err, file.Close())
			file = nil
		}
	}()
	if err := os.MkdirAll(dir, 0750); err != nil {
		return nil, fmt.Errorf("create workspace generation lock directory: %w", err)
	}
	file, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open workspace generation lock: %w", err)
	}
	return file, nil
}
