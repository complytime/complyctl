// SPDX-License-Identifier: Apache-2.0

//go:build unix && !aix

package cli

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func tryGenerationLock(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EINTR) {
		return false, nil
	}
	return err == nil, err
}
