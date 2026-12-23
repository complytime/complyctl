// SPDX-License-Identifier: Apache-2.0

//go:build aix

package cli

import (
	"context"
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// AIX fcntl locks belong to the process and are released when any descriptor
// for the inode closes. Serialize callers before opening a generation lock.
var aixGenerationGate = make(chan struct{}, 1)

func acquireLocalGenerationLock(ctx context.Context) (func(), error) {
	return acquireGenerationProcessGate(ctx, aixGenerationGate)
}

func tryGenerationLock(file *os.File) (bool, error) {
	err := unix.FcntlFlock(file.Fd(), unix.F_SETLK, &unix.Flock_t{
		Type: unix.F_WRLCK, Whence: io.SeekStart,
	})
	if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
		return false, nil
	}
	return err == nil, err
}
