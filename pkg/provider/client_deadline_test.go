// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package provider

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lifecycleFixtureEnv selects the provider behavior served by TestMain in
// lifecycle_test.go. The external fixture owns the value; keep it in sync.
const lifecycleFixtureEnv = "COMPLYCTL_PROVIDER_LIFECYCLE_TEST"

// lifecycleMarkerEnv asks the describe-hang fixture to write an entry marker
// before blocking. Keep the value in sync with lifecycle_test.go.
const lifecycleMarkerEnv = "COMPLYCTL_PROVIDER_DESCRIBE_HANG_MARKER"

// TestClient_DescribeDeadlineBlockedHandlerRetainsUncertainty exercises the
// host-observed boundary: Describe returns a deadline error while the provider
// handler is still blocked, then go-plugin abandons the handler during a
// graceful shutdown that exits 0. The record must still be retained.
func TestClient_DescribeDeadlineBlockedHandlerRetainsUncertainty(t *testing.T) {
	t.Setenv(lifecycleFixtureEnv, "describe-hang")
	marker := filepath.Join(t.TempDir(), "describe-entered")
	t.Setenv(lifecycleMarkerEnv, marker)

	executable, err := os.Executable()
	require.NoError(t, err)
	client, err := NewClient(executable, hclog.NewNullLogger())
	require.NoError(t, err)
	t.Cleanup(client.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = client.Describe(ctx, &DescribeRequest{})
	require.Error(t, err)
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	// The marker proves the handler ran before blocking. Without it, a
	// deadline that expires before RPC entry could false-pass this test.
	require.FileExists(t, marker, "Describe handler must have entered before blocking")
	require.True(t, client.uncertain.Load())

	mgr, err := NewManager(t.TempDir(), nil)
	require.NoError(t, err)
	// Attach the started client exactly as Manager.LoadProviders retains it.
	mgr.clients = append(mgr.clients, client)

	cleanupErr := mgr.CleanupNormal()
	require.ErrorContains(t, cleanupErr, "discovery-only completion or shutdown is uncertain")
	require.NotNil(t, client.cmd)
	require.NotNil(t, client.cmd.ProcessState)
	assert.True(t, client.cmd.ProcessState.Success(),
		"provider must exit 0 for the graceful-shutdown retention boundary")
	assert.True(t, client.uncertain.Load())
	assert.Equal(t, cleanupErr, mgr.CleanupNormal(), "retained uncertainty is sticky")
}

func TestClient_DescribeInterruptedHandlerRetainsUncertainty(t *testing.T) {
	t.Setenv(lifecycleFixtureEnv, "describe-interrupted")
	executable, err := os.Executable()
	require.NoError(t, err)
	client, err := NewClient(executable, hclog.NewNullLogger())
	require.NoError(t, err)
	t.Cleanup(client.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = client.Describe(ctx, &DescribeRequest{})
	require.Equal(t, codes.Internal, status.Code(err))
	require.NoError(t, ctx.Err(), "the live local context must not trigger the cancellation guard")

	err = client.closeNormal()
	require.NotNil(t, client.cmd.ProcessState)
	assert.True(t, client.cmd.ProcessState.Success(), "the blocked implementation must exit 0")
	require.ErrorContains(t, err, "completion or shutdown is uncertain")
	assert.True(t, client.uncertain.Load())
}
