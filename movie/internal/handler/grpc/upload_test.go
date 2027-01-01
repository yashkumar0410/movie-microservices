package grpc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"movieexample.com/gen"
)

func TestUploadFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	lis, err := net.Listen("tcp", "localhost:0")
	assert.NoError(t, err)
	srv := grpc.NewServer()
	gen.RegisterMovieServiceServer(srv, New(nil, dir))
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.NoError(t, err)
	defer conn.Close()

	upload := func(name string, chunks ...string) error {
		stream, err := gen.NewMovieServiceClient(conn).UploadFile(context.Background())
		assert.NoError(t, err)
		for _, c := range chunks {
			_ = stream.Send(&gen.UploadRequest{Filename: name, Chunk: []byte(c)})
		}
		_, err = stream.CloseAndRecv()
		return err
	}

	assert.NoError(t, upload("../../movie.txt", "Hello, ", "world"))
	got, err := os.ReadFile(filepath.Join(dir, "movie.txt"))
	assert.NoError(t, err)
	assert.Equal(t, "Hello, world", string(got))

	for _, name := range []string{"", "..", `..\..`, "/"} {
		assert.Equal(t, codes.InvalidArgument, status.Code(upload(name, "x")), "name %q", name)
	}
	assert.Equal(t, codes.InvalidArgument, status.Code(upload("empty.txt")))
	files, _ := os.ReadDir(dir)
	assert.Len(t, files, 1, "no partial files are left")
}
