// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
)

func TestUpdateState_RefreshesCallerSnapshot(t *testing.T) {
	state := &State{Policies: map[string]PolicyState{
		"stale": {Version: "old"},
	}}
	err := UpdateState(state, t.TempDir(), func(latest *State) error {
		latest.Policies["new"] = PolicyState{Version: "2"}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "2", state.Policies["new"].Version)
	assert.NotContains(t, state.Policies, "stale",
		"the caller must receive the persisted latest snapshot, not its original map")
}

func TestUpdateState_CallbackFailureLeavesCallerUnchanged(t *testing.T) {
	state := &State{Policies: map[string]PolicyState{
		"original": {Version: "1"},
	}}
	refused := errors.New("mutation refused")
	err := UpdateState(state, t.TempDir(), func(latest *State) error {
		latest.Policies["new"] = PolicyState{Version: "2"}
		return refused
	})
	require.ErrorIs(t, err, refused)
	assert.Equal(t, "1", state.Policies["original"].Version)
	assert.NotContains(t, state.Policies, "new")
}

func TestApplyStateUpdate_UncoordinatedCompatibility(t *testing.T) {
	dataDir := t.TempDir()
	state, err := LoadState(dataDir)
	require.NoError(t, err)
	require.NoError(t, state.UpdatePolicyStateWithVerification("existing", "1", "", nil))
	require.NoError(t, SaveState(state, dataDir))
	stale := &State{}

	err = applyStateUpdate(stale, dataDir, func(latest *State) error {
		return latest.UpdatePolicyStateWithVerification("new", "2", "", nil)
	}, nil)
	require.NoError(t, err)
	reloaded, err := LoadState(dataDir)
	require.NoError(t, err)
	assert.Equal(t, "1", reloaded.Policies["existing"].Version)
	assert.Equal(t, "2", reloaded.Policies["new"].Version)
	assert.Equal(t, "1", stale.Policies["existing"].Version)
	assert.Equal(t, "2", stale.Policies["new"].Version)
	assert.True(t, reloaded.Policies["new"].LastUpdated.Equal(stale.Policies["new"].LastUpdated))
}

func TestApplyStateUpdate_ValidationAndSaveFailuresPreserveCaller(t *testing.T) {
	for _, name := range []string{"validation", "save"} {
		t.Run(name, func(t *testing.T) {
			dataDir := t.TempDir()
			state, err := LoadState(dataDir)
			require.NoError(t, err)
			validationErr := errors.New("directory identity changed")
			validate := func() error {
				if name == "validation" {
					return validationErr
				}
				// A directory at the destination makes the atomic rename fail.
				return os.Mkdir(filepath.Join(dataDir, complytime.StateFileName), 0700)
			}
			err = applyStateUpdate(state, dataDir, func(latest *State) error {
				return latest.UpdatePolicyStateWithVerification("new", "2", "", nil)
			}, validate)
			require.Error(t, err)
			if name == "validation" {
				assert.ErrorIs(t, err, validationErr)
				assert.NoFileExists(t, filepath.Join(dataDir, complytime.StateFileName))
			} else {
				assert.ErrorContains(t, err, "failed to write state file")
			}
			assert.Empty(t, state.Policies)
		})
	}
}
