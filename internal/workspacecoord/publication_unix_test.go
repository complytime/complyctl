// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package workspacecoord

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/reportpublication"
)

func TestReadPublicationReport_AllowsLargeReport(t *testing.T) {
	workspace := t.TempDir()
	directory := filepath.Join(workspace, ".complytime", "scan")
	require.NoError(t, os.MkdirAll(directory, 0o700))
	data := []byte(strings.Repeat("a", 9<<20))
	name := "evaluation-log-large.json"
	require.NoError(t, os.WriteFile(filepath.Join(directory, name), data, 0o600))

	access, err := Acquire(Options{Workspace: workspace, Mode: Shared})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, access.Close()) })

	got, info, err := access.ReadPublicationReport(filepath.Join(".complytime", "scan", name))
	require.NoError(t, err)
	assert.Equal(t, data, got)
	require.NotNil(t, info)
	expected, err := os.Stat(filepath.Join(directory, name))
	require.NoError(t, err)
	assert.True(t, os.SameFile(expected, info), "return the exact report's identity")
	assert.Equal(t, int64(len(data)), info.Size())
	assert.Equal(t, name, info.Name())
	assert.True(t, info.Mode().IsRegular())
}

func TestReadPublicationReport_RejectsOverLimitWithoutPartialResult(t *testing.T) {
	workspace := t.TempDir()
	directory := filepath.Join(workspace, reportpublication.ReportDirectory)
	require.NoError(t, os.MkdirAll(directory, 0o700))
	name := "evaluation-log-over-limit.json"
	file, err := os.Create(filepath.Join(directory, name))
	require.NoError(t, err)
	require.NoError(t, file.Truncate(reportpublication.MaxReportBytes+1))
	require.NoError(t, file.Close())
	access, err := Acquire(Options{Workspace: workspace, Mode: Shared})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, access.Close()) })
	data, info, err := access.ReadPublicationReport(filepath.Join(reportpublication.ReportDirectory, name))
	require.ErrorContains(t, err, "publication report byte limit exceeded")
	assert.Nil(t, data, "failed bounded reads must not return a usable partial report")
	assert.Nil(t, info)
}

func TestPublication_ActivityIdentitySharedAccessAndNoClobber(t *testing.T) {
	workspace := t.TempDir()
	first, err := Acquire(Options{Workspace: workspace, Mode: Shared})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, first.Close()) })
	second, err := Acquire(Options{Workspace: workspace, Mode: Shared})
	require.NoError(t, err, "ordinary scans remain concurrent")
	t.Cleanup(func() { assert.NoError(t, second.Close()) })
	start := time.Date(2026, 10, 1, 2, 3, 4, 5, time.UTC)
	activity, err := first.BeginActivity(ActivityOptions{Operation: OperationScan, StartedAt: start})
	require.NoError(t, err)
	id, captured := activity.Identity()
	assert.Equal(t, start, captured)
	record, err := os.ReadFile(activity.Path())
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(record, &fields))
	assert.Equal(t, id, fields["id"])
	assert.Equal(t, start.Format(time.RFC3339Nano), fields["started_at"])
	manifest := reportpublication.Manifest{SchemaVersion: 1, ScanID: id, StartedAt: captured,
		Reports: []reportpublication.Report{{Path: ".complytime/scan/evaluation-log-test.json",
			Format: reportpublication.FormatJSON, SHA256: reportpublication.Digest([]byte("{}"))}}}
	require.NoError(t, first.PublishReportManifest(manifest))
	path := filepath.Join(workspace, reportpublication.Directory, id+".json")
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	_, err = Acquire(Options{Workspace: workspace, Mode: Exclusive})
	assert.ErrorIs(t, err, ErrBusy, "publication does not release scan access")
	assert.Error(t, first.PublishReportManifest(manifest), "never replace an existing operation")
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, original, actual)
	require.NoError(t, activity.CompleteNormal())
	assert.NoFileExists(t, activity.Path())
	assert.FileExists(t, path, "metadata is not activity")
}

func TestPublication_PartialPersistenceNeverCommitsMetadata(t *testing.T) {
	for _, mode := range []string{"short-write", "sync", "close"} {
		t.Run(mode, func(t *testing.T) {
			workspace := t.TempDir()
			access, err := Acquire(Options{Workspace: workspace, Mode: Shared})
			require.NoError(t, err)
			defer func() { assert.NoError(t, access.Close()) }()
			m := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("c", 32),
				StartedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Reports: []reportpublication.Report{{
					Path: ".complytime/scan/evaluation-log-p.json", Format: reportpublication.FormatJSON,
					SHA256: reportpublication.Digest([]byte("{}"))}}}
			failure := errors.New("injected publication sync failure")
			err = access.publishReportManifest(m, func(file *os.File, data []byte) error {
				_, err := file.Write(data[:len(data)/2])
				if err != nil {
					return err
				}
				switch mode {
				case "short-write":
					return io.ErrShortWrite
				case "close":
					return file.Close()
				default:
					return failure
				}
			})
			require.Error(t, err)
			if mode == "sync" {
				assert.ErrorIs(t, err, failure)
			}
			assert.NoFileExists(t, filepath.Join(workspace, reportpublication.Directory, m.ScanID+".json"))
			assert.FileExists(t, filepath.Join(workspace, reportpublication.Directory, ".publication-"+m.ScanID+".tmp"))
		})
	}
}

func TestReadPublicationReport_RefusesAliases(t *testing.T) {
	for _, alias := range []string{"symlink", "hardlink"} {
		t.Run(alias, func(t *testing.T) {
			workspace := t.TempDir()
			directory := filepath.Join(workspace, ".complytime", "scan")
			require.NoError(t, os.MkdirAll(directory, 0o700))
			original := filepath.Join(workspace, "original")
			require.NoError(t, os.WriteFile(original, []byte("{}"), 0o600))
			path := filepath.Join(directory, "evaluation-log-test.json")
			if alias == "symlink" {
				require.NoError(t, os.Symlink(original, path))
			} else {
				require.NoError(t, os.Link(original, path))
			}
			access, err := Acquire(Options{Workspace: workspace, Mode: Shared})
			require.NoError(t, err)
			defer func() { assert.NoError(t, access.Close()) }()
			_, _, err = access.ReadPublicationReport(".complytime/scan/evaluation-log-test.json")
			assert.Error(t, err)
		})
	}
}

func TestPublication_ChangedDirectoryReportsThePublicationPath(t *testing.T) {
	workspace := t.TempDir()
	access, err := Acquire(Options{Workspace: workspace, Mode: Shared})
	require.NoError(t, err)
	defer func() { assert.NoError(t, access.Close()) }()
	m := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("e", 32),
		StartedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Reports: []reportpublication.Report{{
			Path: ".complytime/scan/evaluation-log-p.json", Format: reportpublication.FormatJSON,
			SHA256: reportpublication.Digest([]byte("{}"))}}}
	directory := filepath.Join(workspace, reportpublication.Directory)
	err = access.publishReportManifest(m, func(file *os.File, data []byte) error {
		if err := persistActivity(file, data); err != nil {
			return err
		}
		return os.Rename(directory, directory+"-moved")
	})
	var changed *ActivityError
	require.ErrorAs(t, err, &changed)
	assert.Equal(t, []string{directory}, changed.Paths, "never misdirect recovery to operations/")
	assert.NoFileExists(t, filepath.Join(directory, m.ScanID+".json"))
}
