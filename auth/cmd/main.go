package main

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	grpchandler "movieexample.com/auth/internal/handler/grpc"
	"movieexample.com/gen"
	"movieexample.com/internal/service"
)

func main() {
	service.Run("auth", func(ctx context.Context, s *service.Service, srv *grpc.Server) error {
		secret := []byte(s.Config.JWTSecret)
		if len(secret) == 0 {
			return errors.New("the JWT_SECRET environment variable is required")
		}
		gen.RegisterAuthServiceServer(srv, grpchandler.New(func() []byte { return secret }))
		return nil
	})
}
