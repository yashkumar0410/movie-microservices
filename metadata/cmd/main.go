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
	"movieexample.com/metadata/internal/repository/redis"
	"movieexample.com/metadata/pkg/model"
)

type repository interface {
	Get(ctx context.Context, id string) (*model.Metadata, error)
	Put(ctx context.Context, id string, m *model.Metadata) error
}

func main() {
	service.Run("metadata", func(ctx context.Context, s *service.Service, srv *grpc.Server) error {
		var repo repository = memory.New()
		if dsn := s.Config.MySQL.DSN; dsn != "" {
			db, err := mysql.New(dsn)
			if err != nil {
				return err
			}
			s.OnClose(func() { _ = db.Close() })
			repo = db
		}
		if cfg := s.Config.Redis; cfg.Address != "" {
			cache := redis.New(repo, s.Logger, cfg.Address, cfg.Password)
			s.OnClose(func() { _ = cache.Close() })
			repo = cache
		} else if s.Config.MySQL.DSN != "" {
			repo = cached.New(repo)
		}
		gen.RegisterMetadataServiceServer(srv, grpchandler.New(metadata.New(repo)))
		return nil
	})
}
