// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pluginv2 "github.com/complytime/complyctl/api/plugin"
)

// describeStubClient drives Client.Describe without starting a provider
// subprocess. Only Describe is exercised; the other methods are unused.
type describeStubClient struct {
	describe func(context.Context, *pluginv2.DescribeRequest) (*pluginv2.DescribeResponse, error)
}

func (s describeStubClient) Describe(ctx context.Context, req *pluginv2.DescribeRequest,
	_ ...grpc.CallOption,
) (*pluginv2.DescribeResponse, error) {
	return s.describe(ctx, req)
}

func (describeStubClient) Generate(context.Context, *pluginv2.GenerateRequest,
	...grpc.CallOption,
) (*pluginv2.GenerateResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

func (describeStubClient) Scan(context.Context, *pluginv2.ScanRequest,
	...grpc.CallOption,
) (*pluginv2.ScanResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unused")
}

func newDescribeClient(err error) *Client {
	return &Client{
		executablePath: "stub",
		grpcClient: describeStubClient{
			describe: func(context.Context, *pluginv2.DescribeRequest) (*pluginv2.DescribeResponse, error) {
				return &pluginv2.DescribeResponse{Healthy: true, Version: "stub-v1"}, err
			},
		},
	}
}

func TestClient_DescribeFailureClassification(t *testing.T) {
	live := func(*testing.T) context.Context { return context.Background() }
	canceled := func(*testing.T) context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx
	}
	expired := func(t *testing.T) context.Context {
		t.Helper()
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		t.Cleanup(cancel)
		return ctx
	}

	tests := []struct {
		name          string
		ctx           func(*testing.T) context.Context
		err           error
		wantUncertain bool
	}{
		{name: "success", ctx: live, err: nil},
		{name: "unavailable", ctx: live, err: status.Error(codes.Unavailable, "down")},
		{name: "internal", ctx: live, err: status.Error(codes.Internal, "bad")},
		{name: "unknown", ctx: live, err: status.Error(codes.Unknown, "unknown")},
		{name: "resource exhausted", ctx: live, err: status.Error(codes.ResourceExhausted, "limit")},
		{name: "plain error", ctx: live, err: errors.New("plain")},
		{name: "grpc canceled", ctx: live,
			err: status.Error(codes.Canceled, "canceled"), wantUncertain: true},
		{name: "grpc deadline", ctx: live,
			err: status.Error(codes.DeadlineExceeded, "deadline"), wantUncertain: true},
		{name: "local canceled", ctx: canceled,
			err: status.Error(codes.Canceled, "canceled"), wantUncertain: true},
		{name: "local expired", ctx: expired,
			err: status.Error(codes.DeadlineExceeded, "deadline"), wantUncertain: true},
		{name: "local canceled with unavailable", ctx: canceled,
			err: status.Error(codes.Unavailable, "down"), wantUncertain: true},
		{name: "local expired with internal", ctx: expired,
			err: status.Error(codes.Internal, "bad"), wantUncertain: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newDescribeClient(tc.err)
			ctx := tc.ctx(t)

			resp, err := client.Describe(ctx, &DescribeRequest{})
			if tc.err == nil {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, "stub-v1", resp.Version)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "Describe RPC failed")
			}
			assert.Equal(t, tc.wantUncertain, client.uncertain.Load(),
				"uncertain classification for %s", tc.name)
		})
	}
}

func TestClient_DescribeUncertaintyIsSticky(t *testing.T) {
	calls := 0
	client := &Client{
		executablePath: "stub",
		grpcClient: describeStubClient{
			describe: func(context.Context, *pluginv2.DescribeRequest) (*pluginv2.DescribeResponse, error) {
				calls++
				if calls == 1 {
					return nil, status.Error(codes.DeadlineExceeded, "deadline")
				}
				return &pluginv2.DescribeResponse{Healthy: true, Version: "stub-v1"}, nil
			},
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.Describe(ctx, &DescribeRequest{})
	require.Error(t, err)
	require.True(t, client.uncertain.Load())

	_, err = client.Describe(context.Background(), &DescribeRequest{})
	require.NoError(t, err)
	assert.True(t, client.uncertain.Load(),
		"a later successful Describe must not clear retained uncertainty")
}
