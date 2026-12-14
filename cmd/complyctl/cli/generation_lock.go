// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

const (
	generationLockFilename = "generation.lock"
	generationLockRetry    = 25 * time.Millisecond
)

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
	reported := false
	for ctx.Err() == nil {
		locked, err := tryGenerationLock(file)
		if err != nil {
			release()
			return nil, fmt.Errorf("acquire workspace generation lock: %w", err)
		}
		if locked {
			return release, nil
		}
		if !reported {
			if _, writeErr := fmt.Fprintf(os.Stderr,
				"Waiting for generation lock in workspace %q\n", baseDir); writeErr != nil {
				logger.Warn("Failed to report generation lock wait", "error", writeErr)
			}
			reported = true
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
	file, err = openGenerationLockFile(baseDir, false)
	if err == nil {
		return file, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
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
	file, err = openGenerationLockFile(baseDir, true)
	if err != nil {
		return nil, fmt.Errorf("open workspace generation lock: %w", err)
	}
	return file, nil
}
