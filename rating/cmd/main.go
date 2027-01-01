package main

import (
	"context"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"movieexample.com/gen"
	"movieexample.com/internal/service"
	"movieexample.com/rating/internal/controller/rating"
	grpchandler "movieexample.com/rating/internal/handler/grpc"
	"movieexample.com/rating/internal/repository/memory"
	"movieexample.com/rating/internal/repository/mysql"
)

func main() {
	service.Run("rating", func(ctx context.Context, s *service.Service, srv *grpc.Server) error {
		ingester, err := newIngester(s.Config)
		if err != nil {
			return err
		}
		ctrl := rating.New(memory.New(), ingester)
		if dsn := s.Config.MySQL.DSN; dsn != "" {
			db, err := mysql.New(dsn)
			if err != nil {
				return err
			}
			s.OnClose(func() { _ = db.Close() })
			ctrl = rating.New(db, ingester)
		}
		if ingester != nil {
			go func() {
				if err := ctrl.StartIngestion(ctx); err != nil {
					s.Logger.Error("Rating ingestion stopped", zap.Error(err))
				}
			}()
		}
		gen.RegisterRatingServiceServer(srv, grpchandler.New(ctrl))
		return nil
	})
}
