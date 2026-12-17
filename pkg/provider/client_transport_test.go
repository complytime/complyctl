// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pluginv2 "github.com/complytime/complyctl/api/plugin"
)

func TestClient_DescribeStreamResetRetainsUncertainty(t *testing.T) {
	// The HTTP/2 server turns ErrAbortHandler into RST_STREAM(INTERNAL_ERROR),
	// rather than returning an application gRPC status or cancelling our context.
	entered := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(entered)
		panic(http.ErrAbortHandler)
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	t.Cleanup(server.Close)

	connection, err := grpc.NewClient(strings.TrimPrefix(server.URL, "http://"),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connection.Close()) })
	client := &Client{grpcClient: pluginv2.NewPluginClient(connection)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.Describe(ctx, &DescribeRequest{})
	require.Equal(t, codes.Internal, status.Code(err))
	assert.ErrorContains(t, err, "RST_STREAM")
	assert.NoError(t, ctx.Err())
	select {
	case <-entered:
	default:
		t.Fatal("request never reached the HTTP/2 server")
	}
	assert.True(t, client.uncertain.Load(), "transport reset must not be treated as completed discovery")
}
