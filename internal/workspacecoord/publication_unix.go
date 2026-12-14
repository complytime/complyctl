// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package workspacecoord

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/complytime/complyctl/internal/reportpublication"
)

// ReadPublicationReport reads bounded bytes from the exact successful writer
// path under the held workspace access. Symlink/hardlink aliases are refused.
// Cleanup applies its additional native filesystem/mount checks independently.
func (a *Access) ReadPublicationReport(path string) (data []byte, info os.FileInfo, err error) {
	if _, err := reportpublication.ReportFormat(path); err != nil {
		return nil, nil, err
	}
	if err := a.Validate(); err != nil {
		return nil, nil, err
	}
	parent := a.file
	var dirs []*os.File
	defer func() { err = errors.Join(err, closeActivityDirectories(dirs)) }()
	for _, component := range strings.Split(filepath.Dir(path), string(filepath.Separator)) {
		dir, err := openActivityAt(parent, component, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		if err != nil {
			return nil, nil, err
		}
		dirs = append(dirs, dir)
		parent = dir
	}
	file, err := openActivityAt(parent, filepath.Base(path), unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err = file.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("inspect publication report: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || stat.Nlink != 1 {
		return nil, nil, fmt.Errorf("publication report must be a non-aliased regular file: %q", path)
	}
	data, err = io.ReadAll(io.LimitReader(file, reportpublication.MaxReportBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read publication report: %w", err)
	}
	if len(data) > reportpublication.MaxReportBytes {
		return nil, nil, fmt.Errorf("publication report byte limit exceeded")
	}
	if err := a.Validate(); err != nil {
		return nil, nil, err
	}
	return data, info, nil
}

// PublishReportManifest commits one validated report set, last, without replacing
// an existing operation's metadata. Call after normal provider shutdown and keep
// Access held until publication and activity completion have both finished.
func (a *Access) PublishReportManifest(manifest reportpublication.Manifest) (err error) {
	return a.publishReportManifest(manifest, persistActivity)
}

func (a *Access) publishReportManifest(manifest reportpublication.Manifest,
	persist func(*os.File, []byte) error) (err error) {
	data, err := reportpublication.Encode(manifest)
	if err != nil {
		return err
	}
	dirs, err := a.openCoordinationDirectories(filepath.Base(reportpublication.Directory), true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeActivityDirectories(dirs)) }()
	identities, err := activityDirectoryIdentities(dirs)
	if err != nil {
		return err
	}
	parent := dirs[len(dirs)-1]
	temporary := ".publication-" + manifest.ScanID + ".tmp"
	file, err := openActivityAt(parent, temporary, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create publication temporary: %w", err)
	}
	// A failed temporary is deliberately unclaimed; never certify partial bytes.
	writeErr := persist(file, data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("persist publication temporary: %w", err)
	}
	current, err := a.openCoordinationDirectories(filepath.Base(reportpublication.Directory), false)
	if err != nil {
		return err
	}
	checkErr := a.compareCoordinationDirectories(identities, current, filepath.Base(reportpublication.Directory))
	if err := errors.Join(checkErr, closeActivityDirectories(current)); err != nil {
		return err
	}
	fd, err := directoryFD(parent)
	if err != nil {
		return err
	}
	// Link then unlink supplies portable atomic no-replace publication on both
	// Unix backends. A crash between them leaves a detectable hardlink, which
	// cleanup refuses rather than trusting potentially interrupted metadata.
	err = unix.Linkat(fd, temporary, fd, manifest.ScanID+".json", 0)
	runtime.KeepAlive(parent)
	if err != nil {
		return fmt.Errorf("commit report publication: %w", err)
	}
	err = unix.Unlinkat(fd, temporary, 0)
	runtime.KeepAlive(parent)
	if err != nil {
		return fmt.Errorf("remove publication temporary after commit: %w", err)
	}
	if err := a.syncActivityDirectories(dirs); err != nil {
		return fmt.Errorf("publication committed; durability uncertain: %w", err)
	}
	return a.Validate()
}
