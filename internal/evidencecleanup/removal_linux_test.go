// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestRemovalLinux_UnavailableFacilities(t *testing.T) {
	workspace, _, file, _ := removalFixture(t)
	removalOutsideSentinel(t)
	before := groupSnapshot(t, workspace)
	for _, unavailable := range []string{"mount-id", "openat2"} {
		t.Run(unavailable, func(t *testing.T) {
			mountID := removalMountID
			probe := probeRemovalLinux
			if unavailable == "mount-id" {
				mountID = func(*os.File) (uint64, error) { return 0, unix.ENOSYS }
			} else {
				probe = func(*os.File) error { return unix.ENOSYS }
			}
			guard, err := newRemovalLinuxGuard(file, mountID, probe)
			require.ErrorIs(t, err, unix.ENOSYS)
			assert.Nil(t, guard)
		})
	}
	assert.Equal(t, before, groupSnapshot(t, workspace))
}
