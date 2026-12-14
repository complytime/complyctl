// SPDX-License-Identifier: Apache-2.0

//go:build unix && !aix

package cli

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/complytime/complyctl/internal/complytime"
)

func openGenerationLockFile(baseDir string, create bool) (file *os.File, err error) {
	workspace, err := os.Open(baseDir)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer func() {
		err = errors.Join(err, workspace.Close())
		if err != nil && file != nil {
			err = errors.Join(err, file.Close())
			file = nil
		}
	}()
	fd, err := generationLockFD(workspace)
	if err != nil {
		return nil, err
	}
	if create {
		err = unix.Mkdirat(fd, complytime.WorkspaceDir, 0o750)
		runtime.KeepAlive(workspace)
		if err != nil && !errors.Is(err, unix.EEXIST) {
			return nil, fmt.Errorf("create generation lock directory: %w", err)
		}
	}
	dirFD, err := unix.Openat(fd, complytime.WorkspaceDir,
		unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	runtime.KeepAlive(workspace)
	if err != nil {
		return nil, fmt.Errorf("open generation lock directory: %w", err)
	}
	dir := os.NewFile(uintptr(dirFD), filepath.Join(baseDir, complytime.WorkspaceDir))
	defer func() { err = errors.Join(err, dir.Close()) }()
	flags := unix.O_RDWR | unix.O_NOFOLLOW | unix.O_CLOEXEC
	if create {
		flags |= unix.O_CREAT
	}
	lockFD, err := unix.Openat(dirFD, generationLockFilename, flags, 0o600)
	runtime.KeepAlive(dir)
	if err != nil {
		return nil, fmt.Errorf("open generation lock file: %w", err)
	}
	file = os.NewFile(uintptr(lockFD), filepath.Join(dir.Name(), generationLockFilename))
	info, err := file.Stat()
	if err != nil {
		return file, fmt.Errorf("inspect generation lock file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return file, fmt.Errorf("generation lock file is not regular")
	}
	var stat unix.Stat_t
	if err := unix.Fstat(lockFD, &stat); err != nil {
		return file, fmt.Errorf("inspect generation lock links: %w", err)
	}
	runtime.KeepAlive(file)
	if stat.Nlink != 1 {
		return file, fmt.Errorf("generation lock file has multiple links")
	}
	return file, nil
}

func generationLockFD(file *os.File) (int, error) {
	fd := file.Fd()
	if fd > math.MaxInt {
		return 0, fmt.Errorf("invalid generation lock descriptor")
	}
	return int(fd), nil
}

func tryGenerationLock(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EINTR) {
		return false, nil
	}
	return err == nil, err
}
