package grpc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"movieexample.com/gen"
)

const maxUploadSize = 100 << 20

// UploadFile handles streaming file uploads. The first message must contain the file name.
func (h *Handler) UploadFile(stream gen.MovieService_UploadFileServer) (err error) {
	req, err := stream.Recv()
	if errors.Is(err, io.EOF) {
		return status.Error(codes.InvalidArgument, "empty upload")
	} else if err != nil {
		return err
	}
	// Keep only the last path element, so that a client cannot write outside of the upload directory.
	name := filepath.Base(strings.ReplaceAll(req.Filename, `\`, "/"))
	if req.Filename == "" || !filepath.IsLocal(name) || name == "." {
		return status.Error(codes.InvalidArgument, "invalid file name")
	}
	if err := os.MkdirAll(h.uploadDir, 0o750); err != nil {
		return status.Errorf(codes.Internal, "create upload directory: %v", err)
	}
	// Write to a temporary file, so that a failed upload never leaves a partial file.
	tmp, err := os.CreateTemp(h.uploadDir, ".upload-*")
	if err != nil {
		return status.Errorf(codes.Internal, "create file: %v", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size := 0
	for {
		if size += len(req.Chunk); size > maxUploadSize {
			return status.Errorf(codes.InvalidArgument, "file is larger than %d bytes", maxUploadSize)
		}
		if _, err := tmp.Write(req.Chunk); err != nil {
			return status.Errorf(codes.Internal, "write file: %v", err)
		}
		if req, err = stream.Recv(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return status.Errorf(codes.Internal, "close file: %v", err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(h.uploadDir, name)); err != nil {
		return status.Errorf(codes.Internal, "save file: %v", err)
	}
	return stream.SendAndClose(&gen.UploadResponse{Message: fmt.Sprintf("File %s uploaded successfully", name)})
}
