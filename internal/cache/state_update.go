// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

// UpdateState applies a targeted mutation to the latest state under an
// exclusive interprocess data-directory lock on Linux/macOS, then refreshes
// the caller's snapshot. Other platforms retain uncoordinated state writes,
// matching the existing non-cleanup command compatibility contract.
// All production state writers must use this path, not SaveState directly.
// Lock contention fails with retry guidance; no network or workspace work may
// run inside update, including nested state saves. A failed mutation or save
// leaves the caller unchanged. A post-save lock-close error is reported without
// rolling back the saved state or the refreshed snapshot.
func UpdateState(state *State, dataDir string, update func(*State) error) (err error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return applyStateUpdate(state, dataDir, update, nil)
	}
	access, err := workspacecoord.Acquire(workspacecoord.Options{
		Workspace: dataDir, Mode: workspacecoord.Exclusive,
	})
	if err != nil {
		if errors.Is(err, workspacecoord.ErrBusy) {
			return fmt.Errorf(
				"state store %q is busy with another state writer; "+
					"rerun `complyctl get` after it finishes: %w", dataDir, err)
		}
		return fmt.Errorf(
			"cannot lock state store %q; check directory permissions and "+
				"filesystem directory-locking support before retrying: %w", dataDir, err)
	}
	defer func() { err = errors.Join(err, access.Close()) }()
	return applyStateUpdate(state, access.Path(), update, access.Validate)
}

// applyStateUpdate also serves platforms without directory coordination.
// validate, when present, checks the locked directory before persistence.
func applyStateUpdate(
	state *State, dataDir string, update func(*State) error, validate func() error,
) error {
	latest, err := LoadState(dataDir)
	if err != nil {
		return err
	}
	if err := update(latest); err != nil {
		return err
	}
	if validate != nil {
		if err := validate(); err != nil {
			return err
		}
	}
	if err := SaveState(latest, dataDir); err != nil {
		return err
	}
	*state = *latest
	return nil
}

// CompleteComplypackInvalidation acknowledges only the generation actually
// invalidated in workspace (an absolute, symlink-resolved workspace identity).
// Newer generations and unrelated entries are preserved. A changed generation
// returns an error so the operator retries instead of trusting stale work.
// An empty generation is a no-op without storage access. Successful writes
// refresh *state, as documented by UpdateState.
func CompleteComplypackInvalidation(
	state *State, dataDir, repository, workspace, generation string,
) error {
	if generation == "" {
		return nil
	}
	return UpdateState(state, dataDir, func(latest *State) error {
		ps, exists := latest.GetComplypackState(repository)
		if !exists || ps.InvalidationToken() != generation {
			return fmt.Errorf(
				"complypack %s changed during invalidation; rerun `complyctl get`", repository)
		}
		if ps.InvalidationCompleted == nil {
			ps.InvalidationCompleted = make(map[string]string)
		}
		ps.InvalidationCompleted[workspace] = generation
		latest.Complypacks[repository] = ps
		return nil
	})
}
