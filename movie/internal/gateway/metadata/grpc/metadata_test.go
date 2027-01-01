package grpc

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"movieexample.com/gen"
	"movieexample.com/movie/internal/gateway"
	"movieexample.com/pkg/discovery/static"
)

type fakeServer struct {
	gen.UnimplementedMetadataServiceServer
	calls atomic.Int32
}

func (s *fakeServer) GetMetadata(_ context.Context, req *gen.GetMetadataRequest) (*gen.GetMetadataResponse, error) {
	if req.MovieId == "unknown" {
		return nil, status.Error(codes.NotFound, "not found")
	}
	if s.calls.Add(1) < 3 {
		return nil, status.Error(codes.Unavailable, "try again")
	}
	return &gen.GetMetadataResponse{Metadata: &gen.Metadata{Id: req.MovieId}}, nil
}

func TestGet(t *testing.T) {
	lis, err := net.Listen("tcp", "localhost:0")
	assert.NoError(t, err)
	srv := grpc.NewServer()
	fake := &fakeServer{}
	gen.RegisterMetadataServiceServer(srv, fake)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()
	g := New(static.NewRegistry(map[string][]string{"metadata": {lis.Addr().String()}}), insecure.NewCredentials())

	m, err := g.Get(context.Background(), "1")
	assert.NoError(t, err, "the gateway retries temporary errors")
	assert.Equal(t, "1", m.ID)
	assert.EqualValues(t, 3, fake.calls.Load())

	_, err = g.Get(context.Background(), "unknown")
	assert.ErrorIs(t, err, gateway.ErrNotFound)
}
