// SPDX-License-Identifier: Apache-2.0

//go:build windows

package cli

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"

	"github.com/complytime/complyctl/internal/complytime"
)

func openGenerationLockFile(baseDir string, create bool) (file *os.File, err error) {
	workspace, err := os.OpenRoot(baseDir)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	defer closeWindowsGenerationWorkspace(workspace, &file, &err)
	if err := ensureWindowsGenerationDir(workspace, create); err != nil {
		return nil, err
	}
	dir, err := openWindowsGenerationDir(workspace)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	return openWindowsGenerationFile(dir, create)
}

func closeWindowsGenerationWorkspace(workspace *os.Root, file **os.File, err *error) {
	*err = errors.Join(*err, workspace.Close())
	if *err != nil && *file != nil {
		*err = errors.Join(*err, (*file).Close())
		*file = nil
	}
}

func ensureWindowsGenerationDir(workspace *os.Root, create bool) error {
	if !create {
		return nil
	}
	if err := workspace.Mkdir(complytime.WorkspaceDir, 0o750); err != nil && !os.IsExist(err) {
		return fmt.Errorf("create generation lock directory: %w", err)
	}
	return nil
}

func inspectWindowsGenerationDir(workspace *os.Root) (os.FileInfo, error) {
	info, err := workspace.Lstat(complytime.WorkspaceDir)
	if err != nil {
		return nil, fmt.Errorf("inspect generation lock directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("generation lock directory is not a real directory")
	}
	return info, nil
}

func openWindowsGenerationDir(workspace *os.Root) (*os.Root, error) {
	before, err := inspectWindowsGenerationDir(workspace)
	if err != nil {
		return nil, err
	}
	dir, err := workspace.OpenRoot(complytime.WorkspaceDir)
	if err != nil {
		return nil, fmt.Errorf("open generation lock directory: %w", err)
	}
	if err := verifyWindowsGenerationDir(dir, before); err != nil {
		return nil, errors.Join(err, dir.Close())
	}
	return dir, nil
}

func verifyWindowsGenerationDir(dir *os.Root, before os.FileInfo) error {
	openedDir, err := dir.Stat(".")
	if err != nil {
		return fmt.Errorf("inspect opened generation lock directory: %w", err)
	}
	if !os.SameFile(before, openedDir) {
		return fmt.Errorf("generation lock directory changed")
	}
	return nil
}

func checkWindowsGenerationFile(dir *os.Root, create bool) error {
	info, err := dir.Lstat(generationLockFilename)
	if err != nil {
		if os.IsNotExist(err) && create {
			return nil
		}
		return fmt.Errorf("inspect generation lock file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("generation lock file is not a real regular file")
	}
	return nil
}

func openWindowsGenerationFile(dir *os.Root, create bool) (*os.File, error) {
	if err := checkWindowsGenerationFile(dir, create); err != nil {
		return nil, err
	}
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	file, err := dir.OpenFile(generationLockFilename, flags, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open generation lock file: %w", err)
	}
	if err := verifyWindowsGenerationFile(dir, file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func verifyWindowsGenerationFile(dir *os.Root, file *os.File) error {
	openedLock, err := file.Stat()
	if err != nil {
		return fmt.Errorf("inspect opened generation lock file: %w", err)
	}
	currentLock, err := dir.Lstat(generationLockFilename)
	if err != nil {
		return fmt.Errorf("reinspect generation lock file: %w", err)
	}
	if !currentLock.Mode().IsRegular() || !os.SameFile(openedLock, currentLock) {
		return fmt.Errorf("generation lock file changed")
	}
	return verifyWindowsGenerationLinks(file)
}

func verifyWindowsGenerationLinks(file *os.File) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil {
		return fmt.Errorf("inspect generation lock links: %w", err)
	}
	if info.NumberOfLinks != 1 {
		return fmt.Errorf("generation lock file has multiple links")
	}
	return nil
}

func tryGenerationLock(file *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(file.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
