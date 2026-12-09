// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutcome_InvalidUTF8FilesRemovalOrder(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(fmt.Sprintf("partial=%t", partial), func(t *testing.T) {
			workspace := t.TempDir()
			requirePreviewSupport(t, workspace)
			unit := addGroupEvaluation(t, workspace, "ampel", "bytes", groupOldStart)
			for _, name := range []string{"proof~\xfe", "proof~\xff", "z-remaining"} {
				require.NoError(t, os.WriteFile(filepath.Join(workspace, unit, name), []byte("proof"), 0o600))
			}
			before := groupSnapshot(t, workspace)
			preview, err := Preview(previewOptions(t, workspace))
			require.NoError(t, err)
			assertPathByteWire(t, PreviewOutcome(preview, err), map[string]string{})
			assert.Equal(t, before, groupSnapshot(t, workspace))
			stop := errors.New("injected stop after byte paths")
			result, err := runPrepared(t, workspace,
				func(workspace *os.File, path string, identity os.FileInfo) (*removal, error) {
					r, err := prepareRemoval(workspace, path, identity)
					if err != nil {
						return nil, err
					}
					r.unlink = func(parent *os.File, name string, directory bool) error {
						if partial && name == "z-remaining" {
							return stop
						}
						return unlinkRemovalEntry(parent, name, directory)
					}
					return r, nil
				})
			if partial {
				require.ErrorIs(t, err, stop)
			} else {
				require.NoError(t, err)
			}
			outcome := ExecutionOutcome(result, err)
			wantRemoved := []string{filepath.Join(unit, "first.json"),
				filepath.Join(unit, "nested", "second.json"), filepath.Join(unit, "nested"),
				filepath.Join(unit, "proof~\xfe"), filepath.Join(unit, "proof~\xff")}
			if partial {
				assert.FileExists(t, filepath.Join(workspace, unit, "z-remaining"))
				assert.Equal(t, OutcomePartial, outcome.Groups[0].Status)
			} else {
				wantRemoved = append(wantRemoved, filepath.Join(unit, "z-remaining"), unit)
				assert.NoDirExists(t, filepath.Join(workspace, unit))
				assert.Equal(t, OutcomeDeleted, outcome.Groups[0].Status)
			}
			assert.Equal(t, wantRemoved, outcome.RemovedPaths)
			assert.Equal(t, wantRemoved, outcome.Groups[0].RemovedPaths)
			assert.Equal(t, wantRemoved, outcome.Groups[0].Members[0].RemovedPaths)
			want := map[string]string{}
			for _, prefix := range []string{"/removed_paths", "/groups/0/removed_paths",
				"/groups/0/members/0/removed_paths"} {
				want[prefix+"/3"] = filepath.Join(unit, "proof~\xfe")
				want[prefix+"/4"] = filepath.Join(unit, "proof~\xff")
			}
			assertPathByteWire(t, outcome, want)
			assert.NoFileExists(t, filepath.Join(workspace, unit, "proof~\xfe"))
			assert.NoFileExists(t, filepath.Join(workspace, unit, "proof~\xff"))
		})
	}
}
