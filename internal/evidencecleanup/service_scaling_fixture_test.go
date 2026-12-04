// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

const scalingFixtureLinuxFallback = "/dev/shm"

type scalingFixtureAccess interface {
	CheckCleanupSupport() error
	Close() error
}

type scalingFixtureProbe struct {
	acquire      func(string) (scalingFixtureAccess, error)
	cleanup      func(func())
	cleanupError func(error)
}

func (p scalingFixtureProbe) check(path string) (bool, error) {
	access, err := p.acquire(path)
	if err != nil {
		return false, fmt.Errorf("acquire scaling fixture %q: %w", path, err)
	}
	closeAccess := sync.OnceValue(access.Close)
	// Register before probing or returning to a caller's fatal assertion. Close
	// is also attempted now, so fallback selection never retains the old lock.
	p.cleanup(func() {
		if err := closeAccess(); err != nil {
			p.cleanupError(err)
		}
	})
	supportErr := access.CheckCleanupSupport()
	if closeErr := closeAccess(); closeErr != nil {
		return false, fmt.Errorf("release scaling fixture %q: %w", path, errors.Join(supportErr, closeErr))
	}
	if errors.Is(supportErr, workspacecoord.ErrUnsupportedFilesystem) {
		return false, nil
	}
	if supportErr != nil {
		return false, fmt.Errorf("probe scaling fixture %q: %w", path, supportErr)
	}
	return true, nil
}

type scalingFixtureSelection struct {
	primary        string
	fallbackParent string
	probe          func(string) (bool, error)
	allocate       func(string) (string, error)
}

func selectScalingFixture(opts scalingFixtureSelection) (string, error) {
	supported, err := opts.probe(opts.primary)
	if err != nil {
		return "", err
	}
	if supported {
		return opts.primary, nil
	}
	if opts.fallbackParent == "" {
		return "", fmt.Errorf("scaling fixture requires supported local storage; temporary directory %q is unsupported and no automatic fallback is available", opts.primary)
	}
	fallback, err := opts.allocate(opts.fallbackParent)
	if err != nil {
		return "", fmt.Errorf("allocate scaling fixture under %q: %w", opts.fallbackParent, err)
	}
	supported, err = opts.probe(fallback)
	if err != nil {
		return "", err
	}
	if !supported {
		return "", fmt.Errorf("scaling fixture requires supported local storage; both %q and fallback %q were refused", opts.primary, fallback)
	}
	return fallback, nil
}

func scalingFixtureWorkspace(t testing.TB) string {
	t.Helper()
	probe := scalingFixtureProbe{acquire: func(path string) (scalingFixtureAccess, error) {
		return workspacecoord.Acquire(workspacecoord.Options{Workspace: path, Mode: workspacecoord.Exclusive})
	}, cleanup: t.Cleanup, cleanupError: func(err error) { assert.NoError(t, err) }}
	opts := scalingFixtureSelection{primary: t.TempDir(), probe: probe.check}
	if runtime.GOOS == "linux" {
		opts.fallbackParent = scalingFixtureLinuxFallback
	}
	opts.allocate = func(parent string) (string, error) {
		// TempDir cannot select another filesystem. Own only this private runtime
		// directory; do not mount anything, change global TMPDIR, or put builds here.
		path, err := os.MkdirTemp(parent, "complyctl-scaling-")
		if err != nil {
			return "", err
		}
		t.Cleanup(func() { assert.NoError(t, os.RemoveAll(path)) })
		return path, nil
	}
	workspace, err := selectScalingFixture(opts)
	require.NoError(t, err, "scaling assertions must execute; unsupported fixture storage is not a skip")
	if workspace != opts.primary {
		t.Logf("scaling fixture: default storage refused; using private supported runtime directory %s", workspace)
	}
	return workspace
}

type fakeScalingFixtureAccess struct {
	check func() error
	close func() error
}

func (a fakeScalingFixtureAccess) CheckCleanupSupport() error { return a.check() }
func (a fakeScalingFixtureAccess) Close() error               { return a.close() }

func TestScalingFixtureProbe_RegistersEarlyAndReleasesEveryResult(t *testing.T) {
	unexpected, closeFailure := errors.New("probe failure"), errors.New("close failure")
	for _, tc := range []struct {
		name                          string
		supportErr, closeErr, wantErr error
		wantSupported                 bool
	}{
		{name: "supported", wantSupported: true},
		{name: "unsupported", supportErr: workspacecoord.ErrUnsupportedFilesystem},
		{name: "unexpected", supportErr: unexpected, wantErr: unexpected},
		{name: "close-failed", closeErr: closeFailure, wantErr: closeFailure},
		{name: "unsupported-and-close-failed", supportErr: workspacecoord.ErrUnsupportedFilesystem, closeErr: closeFailure, wantErr: closeFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cleanup func()
			closes := 0
			var cleanupErr error
			probe := scalingFixtureProbe{cleanup: func(fn func()) { cleanup = fn }, cleanupError: func(err error) { cleanupErr = err },
				acquire: func(string) (scalingFixtureAccess, error) {
					return fakeScalingFixtureAccess{check: func() error {
						require.NotNil(t, cleanup, "cleanup must precede support checking or any fatal caller assertion")
						return tc.supportErr
					}, close: func() error { closes++; return tc.closeErr }}, nil
				}}
			supported, err := probe.check("fixture")
			assert.Equal(t, tc.wantSupported, supported)
			if tc.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.wantErr)
			}
			assert.Equal(t, 1, closes, "lock is released before returning to the caller")
			cleanup()
			assert.Equal(t, 1, closes, "registered cleanup never double-closes access")
			assert.ErrorIs(t, cleanupErr, tc.closeErr)
		})
	}
}

func TestScalingFixtureProbe_AcquisitionFailureAndAbortCleanup(t *testing.T) {
	failure := errors.New("acquisition failed")
	registered := false
	probe := scalingFixtureProbe{acquire: func(string) (scalingFixtureAccess, error) { return nil, failure },
		cleanup: func(func()) { registered = true }}
	_, err := probe.check("fixture")
	assert.ErrorIs(t, err, failure)
	assert.False(t, registered)
	var cleanup func()
	closes := 0
	probe = scalingFixtureProbe{acquire: func(string) (scalingFixtureAccess, error) {
		return fakeScalingFixtureAccess{check: func() error { panic("simulated setup abort") },
			close: func() error { closes++; return nil }}, nil
	}, cleanup: func(fn func()) { cleanup = fn }, cleanupError: func(err error) { assert.NoError(t, err) }}
	assert.PanicsWithValue(t, "simulated setup abort", func() { _, _ = probe.check("fixture") })
	require.NotNil(t, cleanup)
	cleanup()
	assert.Equal(t, 1, closes)
}

func TestScalingFixtureProbe_RealAccessReleaseAndRefusalRemainEnforced(t *testing.T) {
	workspace := t.TempDir()
	before := groupSnapshot(t, workspace)
	probe := scalingFixtureProbe{acquire: func(path string) (scalingFixtureAccess, error) {
		return workspacecoord.Acquire(workspacecoord.Options{Workspace: path, Mode: workspacecoord.Exclusive})
	}, cleanup: t.Cleanup, cleanupError: func(err error) { assert.NoError(t, err) }}
	supported, err := probe.check(workspace)
	require.NoError(t, err)
	access, err := workspacecoord.Acquire(workspacecoord.Options{Workspace: workspace, Mode: workspacecoord.Exclusive})
	if err != nil {
		require.NoError(t, err, "the probe must release its real kernel lock before returning")
	}
	closeAccess := sync.OnceValue(access.Close)
	t.Cleanup(func() { assert.NoError(t, closeAccess()) })
	supportErr := access.CheckCleanupSupport()
	require.NoError(t, closeAccess())
	if supported {
		require.NoError(t, supportErr)
	} else {
		require.ErrorIs(t, supportErr, workspacecoord.ErrUnsupportedFilesystem)
		_, err = Preview(previewOptions(t, workspace))
		require.ErrorIs(t, err, workspacecoord.ErrUnsupportedFilesystem)
		_, err = Run(executionOptions(t, workspace))
		require.ErrorIs(t, err, workspacecoord.ErrUnsupportedFilesystem)
	}
	assert.Equal(t, before, groupSnapshot(t, workspace), "probing/refusal never modifies the workspace")
}

func TestScalingFixtureSelection_UsesOnlyBoundedSupportedCandidates(t *testing.T) {
	failure := errors.New("injected setup failure")
	for _, tc := range []struct {
		name                                   string
		primarySupported, fallbackSupported    bool
		primaryErr, allocationErr, fallbackErr error
		parent                                 string
		wantPath                               string
		wantErr                                error
	}{
		{name: "primary", primarySupported: true, wantPath: "primary"},
		{name: "fallback", parent: "fallback-parent", fallbackSupported: true, wantPath: "fallback"},
		{name: "no-fallback"},
		{name: "both-unsupported", parent: "fallback-parent"},
		{name: "primary-error-is-not-unsupported", primaryErr: failure, parent: "fallback-parent", wantErr: failure},
		{name: "release-error-must-not-trigger-fallback", primaryErr: errors.Join(workspacecoord.ErrUnsupportedFilesystem, failure), parent: "fallback-parent", wantErr: failure},
		{name: "allocation-error", parent: "fallback-parent", allocationErr: failure, wantErr: failure},
		{name: "fallback-error", parent: "fallback-parent", fallbackErr: failure, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var probed []string
			allocations := 0
			path, err := selectScalingFixture(scalingFixtureSelection{primary: "primary", fallbackParent: tc.parent,
				probe: func(path string) (bool, error) {
					probed = append(probed, path)
					if path == "primary" {
						return tc.primarySupported, tc.primaryErr
					}
					assert.Equal(t, "fallback", path)
					return tc.fallbackSupported, tc.fallbackErr
				}, allocate: func(parent string) (string, error) {
					allocations++
					assert.Equal(t, tc.parent, parent)
					return "fallback", tc.allocationErr
				}})
			assert.Equal(t, tc.wantPath, path)
			if tc.wantPath != "" {
				require.NoError(t, err)
			} else if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.ErrorContains(t, err, "supported local storage")
			}
			assert.Equal(t, "primary", probed[0])
			assert.LessOrEqual(t, len(probed), 2, "never search an unbounded set of host directories")
			assert.LessOrEqual(t, allocations, 1)
			if tc.primarySupported || tc.primaryErr != nil || tc.parent == "" {
				assert.Zero(t, allocations)
			}
		})
	}
}
