// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pluginv2 "github.com/complytime/complyctl/api/plugin"
)

type describeImplementation struct {
	Provider
	describe func(context.Context) (*DescribeResponse, error)
}

func (p describeImplementation) Describe(ctx context.Context, _ *DescribeRequest) (*DescribeResponse, error) {
	return p.describe(ctx)
}

type describeTransport struct {
	grpc.ServerTransportStream
	returned bool
	trailers metadata.MD
	err      error
}

func (s *describeTransport) SetTrailer(trailer metadata.MD) error {
	if !s.returned {
		return errors.New("completion was published before Describe returned")
	}
	s.trailers = trailer.Copy()
	return s.err
}

func TestGRPCServer_DescribeCompletion(t *testing.T) {
	for _, name := range []string{"success", "completed error", "trailer failure"} {
		t.Run(name, func(t *testing.T) {
			transport := &describeTransport{}
			if name == "trailer failure" {
				transport.err = errors.New("stream closed")
			}
			providerErr := status.Error(codes.Unavailable, "provider discovery failed")
			server := &grpcServer{impl: describeImplementation{
				describe: func(context.Context) (*DescribeResponse, error) {
					transport.returned = true
					if name == "success" {
						return &DescribeResponse{Healthy: false, ErrorMessage: "tools missing"}, nil
					}
					return nil, providerErr
				},
			}}
			ctx := grpc.NewContextWithServerTransportStream(context.Background(), transport)
			response, err := server.Describe(ctx, &pluginv2.DescribeRequest{})
			if name == "success" {
				require.NoError(t, err)
				require.NotNil(t, response)
				assert.False(t, response.Healthy)
				assert.Equal(t, "tools missing", response.ErrorMessage)
				assert.Empty(t, transport.trailers)
				return
			}
			require.ErrorIs(t, err, providerErr)
			assert.Nil(t, response)
			assert.Equal(t, []string{describeCompletionVersion},
				transport.trailers.Get(describeCompletionTrailer))
			assert.Equal(t, codes.Unavailable, status.Code(err))
			if transport.err != nil {
				assert.ErrorIs(t, err, transport.err)
			}
		})
	}
}
