package main

import (
	"context"

	"google.golang.org/grpc"
	"movieexample.com/gen"
	"movieexample.com/internal/service"
	"movieexample.com/metadata/internal/controller/metadata"
	grpchandler "movieexample.com/metadata/internal/handler/grpc"
	"movieexample.com/metadata/internal/repository/cached"
	"movieexample.com/metadata/internal/repository/memory"
	"movieexample.com/metadata/internal/repository/mysql"
)

func main() {
	service.Run("metadata", func(ctx context.Context, s *service.Service, srv *grpc.Server) error {
		ctrl := metadata.New(memory.New())
		if dsn := s.Config.MySQL.DSN; dsn != "" {
			db, err := mysql.New(dsn)
			if err != nil {
				return err
			}
			s.OnClose(func() { _ = db.Close() })
			ctrl = metadata.New(cached.New(db))
		}
		gen.RegisterMetadataServiceServer(srv, grpchandler.New(ctrl))
		return nil
	})
}
