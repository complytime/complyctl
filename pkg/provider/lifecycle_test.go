// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package provider_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	goplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pluginv2 "github.com/complytime/complyctl/api/plugin"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/pkg/provider"
)

const lifecycleHelperEnv = "COMPLYCTL_PROVIDER_LIFECYCLE_TEST"

// TestMain lets lifecycle tests launch this binary using the existing provider
// executable contract, without a compiler, registry, or modified wire protocol.
func TestMain(m *testing.M) {
	if os.Getenv(lifecycleHelperEnv) == "describe-legacy" {
		goplugin.Serve(&goplugin.ServeConfig{
			HandshakeConfig: provider.Handshake,
			Plugins:         map[string]goplugin.Plugin{"evaluator": &legacyLifecyclePlugin{}},
			GRPCServer:      goplugin.DefaultGRPCServer,
		})
		os.Exit(0)
	}
	if os.Getenv(lifecycleHelperEnv) != "" {
		provider.Serve(lifecycleProvider{})
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// This adapter models an older SDK: the handler completes with an error but
// sends no completion trailer. It still uses the unchanged provider protocol.
type legacyLifecyclePlugin struct{ goplugin.Plugin }

func (*legacyLifecyclePlugin) GRPCServer(_ *goplugin.GRPCBroker, server *grpc.Server) error {
	pluginv2.RegisterPluginServer(server, legacyLifecycleServer{})
	return nil
}

func (*legacyLifecyclePlugin) GRPCClient(_ context.Context, _ *goplugin.GRPCBroker,
	connection *grpc.ClientConn,
) (interface{}, error) {
	return pluginv2.NewPluginClient(connection), nil
}

type legacyLifecycleServer struct {
	pluginv2.UnimplementedPluginServer
}

func (legacyLifecycleServer) Describe(context.Context, *pluginv2.DescribeRequest) (*pluginv2.DescribeResponse, error) {
	return nil, status.Error(codes.Unavailable, "legacy Describe completed without attestation")
}

type lifecycleProvider struct{}

func (lifecycleProvider) Describe(ctx context.Context, _ *provider.DescribeRequest) (*provider.DescribeResponse, error) {
	if os.Getenv(lifecycleHelperEnv) == "describe-rpc" {
		return nil, status.Error(codes.Unavailable, "Describe transport failure")
	}
	if os.Getenv(lifecycleHelperEnv) == "describe-exit" {
		// Stale/incompatible provider that self-exits during discovery:
		// normal shutdown is not confirmed, so the activity record must be kept.
		os.Exit(44)
	}
	if os.Getenv(lifecycleHelperEnv) == "describe-hang" {
		// Marker env is test-only and set by the in-package deadline test.
		// Keep the name in sync with lifecycleMarkerEnv there.
		if marker := os.Getenv("COMPLYCTL_PROVIDER_DESCRIBE_HANG_MARKER"); marker != "" {
			// #nosec G703 -- marker path is a test-only t.TempDir value set by this test process.
			if err := os.WriteFile(marker, []byte("entered\n"), 0o600); err != nil {
				os.Exit(29)
			}
		}
		// Ignore context cancellation and remain blocked past the client
		// deadline; go-plugin's non-graceful Stop abandons this handler.
		<-make(chan struct{})
	}
	if os.Getenv(lifecycleHelperEnv) == "describe-interrupted" {
		// End the real response stream without completing the implementation.
		// This also proves that observing ordinary gRPC trailers is insufficient.
		stream, ok := grpc.ServerTransportStreamFromContext(ctx).(interface {
			WriteStatus(*status.Status) error
		})
		if !ok {
			os.Exit(30)
		}
		if err := stream.WriteStatus(status.New(codes.Internal, "Describe stream interrupted")); err != nil {
			os.Exit(31)
		}
		<-make(chan struct{})
	}
	return &provider.DescribeResponse{Healthy: true, Version: "lifecycle-test"}, nil
}

func (lifecycleProvider) Generate(context.Context, *provider.GenerateRequest) (*provider.GenerateResponse, error) {
	if os.Getenv(lifecycleHelperEnv) == "generate-rpc" {
		return nil, status.Error(codes.Unavailable, "Generate transport failure")
	}
	return &provider.GenerateResponse{ErrorMessage: "handled failure"}, nil
}

func (lifecycleProvider) Scan(context.Context, *provider.ScanRequest) (*provider.ScanResponse, error) {
	if os.Getenv(lifecycleHelperEnv) == "scan-rpc" {
		return nil, status.Error(codes.Unavailable, "Scan transport failure")
	}
	return &provider.ScanResponse{Errors: []string{"handled failure"}}, nil
}

func TestManager_CleanupNormal_TracksRPCCompletion(t *testing.T) {
	modes := []string{
		"handled", "describe-rpc", "describe-exit", "describe-legacy", "generate-rpc", "scan-rpc",
	}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			t.Setenv(lifecycleHelperEnv, mode)
			t.Setenv(complytime.SystemProviderDirEnvVar, t.TempDir())
			dir := t.TempDir()
			executable, err := os.Executable()
			require.NoError(t, err)
			require.NoError(t, os.Symlink(executable, filepath.Join(dir, "complyctl-provider-lifecycle")))
			mgr, err := provider.NewManager(dir, nil)
			require.NoError(t, err)
			// Safe fallback if an assertion stops the test before explicit cleanup.
			defer func() { _ = mgr.CleanupNormal() }()
			require.NoError(t, mgr.LoadProviders())
			if mode == "describe-rpc" || mode == "describe-exit" || mode == "describe-legacy" {
				assert.Empty(t, mgr.ListProviders(), "skipped clients still belong to cleanup")
			} else {
				loaded, err := mgr.GetProvider("lifecycle")
				require.NoError(t, err)
				gen, err := loaded.Client.Generate(context.Background(), &provider.GenerateRequest{})
				if mode == "generate-rpc" {
					require.ErrorContains(t, err, "Generate transport failure")
				} else {
					require.NoError(t, err)
					assert.False(t, gen.Success)
					assert.Equal(t, "handled failure", gen.ErrorMessage)
				}
				scan, err := loaded.Client.Scan(context.Background(), &provider.ScanRequest{})
				if mode == "scan-rpc" {
					require.ErrorContains(t, err, "Scan transport failure")
				} else {
					require.NoError(t, err)
					assert.Equal(t, []string{"handled failure"}, scan.Errors)
				}
			}
			err = mgr.CleanupNormal()
			switch mode {
			case "handled", "describe-rpc":
				require.NoError(t, err, "discovery-only failure with graceful shutdown must not retain")
			case "describe-exit", "describe-legacy":
				require.ErrorContains(t, err, "discovery-only completion or shutdown is uncertain")
			default:
				require.ErrorContains(t, err, "operation completion or shutdown is uncertain")
			}
			assert.Equal(t, err, mgr.CleanupNormal(), "later cleanup cannot erase uncertainty")
		})
	}
}

func TestManager_CleanupNormal_StartupFailure(t *testing.T) {
	t.Setenv(complytime.SystemProviderDirEnvVar, t.TempDir())
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "complyctl-provider-broken"),
		[]byte("not an executable format"), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(dir, "complyctl-provider-broken"), 0o700))
	mgr, err := provider.NewManager(dir, nil)
	require.NoError(t, err)
	require.ErrorContains(t, mgr.LoadProviders(), "failed to create client")
	require.ErrorContains(t, mgr.CleanupNormal(), "startup did not complete normally")
	assert.Empty(t, mgr.ListProviders())
}

func TestClient_Close_ZeroValue(t *testing.T) {
	client := &provider.Client{}
	assert.NotPanics(t, func() { client.Close() })
	assert.NotPanics(t, func() { client.Close() })
}
