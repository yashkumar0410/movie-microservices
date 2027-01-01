package main

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"movieexample.com/gen"
	"movieexample.com/internal/service"
	"movieexample.com/movie/internal/controller/movie"
	metadatagateway "movieexample.com/movie/internal/gateway/metadata/grpc"
	ratinggateway "movieexample.com/movie/internal/gateway/rating/grpc"
	grpchandler "movieexample.com/movie/internal/handler/grpc"
	consullock "movieexample.com/movie/internal/lock/consul"
	"movieexample.com/movie/internal/processor"
)

func main() {
	service.Run("movie", func(ctx context.Context, s *service.Service, srv *grpc.Server) error {
		if s.Config.Processor.Enabled {
			addr := s.Config.ServiceDiscovery.Consul.Address
			if addr == "" {
				return errors.New("the processor needs Consul for its distributed lock")
			}
			lock, err := consullock.NewLockProvider(s.Logger, addr)
			if err != nil {
				return err
			}
			s.OnClose(func() {
				if err := lock.Close(); err != nil {
					s.Logger.Error("Failed to close the lock provider", zap.Error(err))
				}
			})
			go func() {
				if err := processor.New(s.Logger, lock).Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
					s.Logger.Error("Processor stopped", zap.Error(err))
				}
			}()
		}
		ctrl := movie.New(
			ratinggateway.New(s.Registry, s.ClientCreds),
			metadatagateway.New(s.Registry, s.ClientCreds),
		)
		gen.RegisterMovieServiceServer(srv, grpchandler.New(ctrl, s.Config.UploadDir))
		return nil
	})
}
