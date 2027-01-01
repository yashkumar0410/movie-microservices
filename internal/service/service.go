// Package service contains the startup and shutdown code shared by all services:
// logging, tracing, metrics, profiling, service discovery, TLS and the gRPC server.
package service

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/pprof"
	"os/signal"
	"syscall"
	"time"

	"github.com/uber-go/tally"
	"github.com/uber-go/tally/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"movieexample.com/internal/config"
	"movieexample.com/internal/grpcutil"
	"movieexample.com/pkg/discovery"
	"movieexample.com/pkg/discovery/consul"
	"movieexample.com/pkg/discovery/static"
	"movieexample.com/pkg/tracing"
)

// Service holds the dependencies that a service needs to start.
type Service struct {
	Name        string
	Config      *config.Config
	Logger      *zap.Logger
	Registry    discovery.Registry
	ClientCreds credentials.TransportCredentials

	serverCreds credentials.TransportCredentials
	scope       tally.Scope
	closers     []func()
}

// Run loads the configuration, calls setup to register the gRPC handlers, and
// serves requests until the process receives an interrupt or termination signal.
func Run(name string, setup func(ctx context.Context, s *Service, srv *grpc.Server) error) {
	configPath := flag.String("config", "default.yaml", "path to the configuration file")
	flag.Parse()
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	logger = logger.With(zap.String("service", name))
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatal("Failed to load configuration", zap.Error(err))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	s := &Service{Name: name, Config: cfg, Logger: logger}
	err = s.run(ctx, setup)
	for i := len(s.closers) - 1; i >= 0; i-- {
		s.closers[i]()
	}
	if err != nil {
		logger.Fatal("Service failed", zap.Error(err))
	}
	logger.Info("Service stopped")
	_ = logger.Sync()
}

// OnClose registers a function to call on shutdown, in reverse order of registration.
func (s *Service) OnClose(f func()) { s.closers = append(s.closers, f) }

func (s *Service) run(ctx context.Context, setup func(context.Context, *Service, *grpc.Server) error) error {
	if err := s.setupTracing(); err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	s.setupMetrics()
	s.setupProfiling()

	var err error
	if s.serverCreds, err = grpcutil.ServerCredentials(s.Config.TLS.CertFile, s.Config.TLS.KeyFile); err != nil {
		return fmt.Errorf("server TLS: %w", err)
	}
	if s.ClientCreds, err = grpcutil.ClientCredentials(s.Config.TLS.CAFile); err != nil {
		return fmt.Errorf("client TLS: %w", err)
	}
	if addr := s.Config.ServiceDiscovery.Consul.Address; addr != "" {
		if s.Registry, err = consul.NewRegistry(addr); err != nil {
			return fmt.Errorf("consul: %w", err)
		}
	} else {
		s.Registry = static.NewRegistry(s.Config.ServiceDiscovery.Static)
	}

	srv := s.newServer()
	if err := setup(ctx, s, srv); err != nil {
		return err
	}
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", s.Config.API.Port))
	if err != nil {
		return err
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(lis) }()

	instanceID := discovery.GenerateInstanceID(s.Name)
	hostPort := net.JoinHostPort(s.Config.API.AdvertiseHost, fmt.Sprint(s.Config.API.Port))
	if err := s.Registry.Register(ctx, instanceID, s.Name, hostPort); err != nil {
		srv.Stop()
		return fmt.Errorf("register service: %w", err)
	}
	go s.reportHealthy(ctx, instanceID)
	s.Logger.Info("Service started", zap.Int("port", s.Config.API.Port))

	select {
	case err = <-serveErr:
	case <-ctx.Done():
		s.Logger.Info("Attempting graceful shutdown")
	}
	// Deregister first, so that no new requests are routed here while draining.
	if derr := s.Registry.Deregister(context.Background(), instanceID, s.Name); derr != nil {
		s.Logger.Error("Failed to deregister", zap.Error(derr))
	}
	done := make(chan struct{})
	go func() { srv.GracefulStop(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		srv.Stop()
	}
	return err
}

func (s *Service) reportHealthy(ctx context.Context, instanceID string) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		if err := s.Registry.ReportHealthyState(instanceID, s.Name); err != nil {
			s.Logger.Error("Failed to report healthy state", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) newServer() *grpc.Server {
	interceptors := []grpc.UnaryServerInterceptor{s.countRequests}
	if rl := s.Config.RateLimit; rl.RequestsPerSecond > 0 {
		interceptors = append(interceptors, RateLimit(rate.NewLimiter(rate.Limit(rl.RequestsPerSecond), max(rl.Burst, 1))))
	}
	srv := grpc.NewServer(
		grpc.Creds(s.serverCreds),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(interceptors...),
	)
	reflection.Register(srv)
	return srv
}

// RateLimit rejects unary requests that exceed the limit.
func RateLimit(l *rate.Limiter) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		if !l.Allow() {
			return nil, status.Error(codes.ResourceExhausted, "rate limit exceeded, please retry later")
		}
		return next(ctx, req)
	}
}

func (s *Service) countRequests(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	res, err := next(ctx, req)
	s.scope.Tagged(map[string]string{
		"method": info.FullMethod,
		"code":   status.Code(err).String(),
	}).Counter("grpc_requests_total").Inc(1)
	return res, err
}

func (s *Service) setupTracing() error {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	if s.Config.Jaeger.URL == "" {
		return nil
	}
	tp, err := tracing.NewJaegerProvider(s.Config.Jaeger.URL, s.Name)
	if err != nil {
		return err
	}
	otel.SetTracerProvider(tp)
	s.OnClose(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tp.Shutdown(ctx); err != nil {
			s.Logger.Error("Failed to shut down the tracing provider", zap.Error(err))
		}
	})
	return nil
}

func (s *Service) setupMetrics() {
	if s.Config.Prometheus.MetricsPort == 0 {
		s.scope = tally.NoopScope
		return
	}
	reporter := prometheus.NewReporter(prometheus.Options{})
	var closer io.Closer
	s.scope, closer = tally.NewRootScope(tally.ScopeOptions{
		Tags:           map[string]string{"service": s.Name},
		CachedReporter: reporter,
		Separator:      prometheus.DefaultSeparator,
		// Without this, the names of tally's own metrics are not valid in Prometheus and it panics.
		SanitizeOptions: &prometheus.DefaultSanitizerOpts,
	}, time.Second)
	s.OnClose(func() { _ = closer.Close() })
	s.scope.Counter("service_started").Inc(1)
	mux := http.NewServeMux()
	mux.Handle("/metrics", reporter.HTTPHandler())
	s.serveHTTP("metrics", fmt.Sprintf(":%d", s.Config.Prometheus.MetricsPort), mux)
}

func (s *Service) setupProfiling() {
	if s.Config.Pprof.Address == "" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	s.serveHTTP("pprof", s.Config.Pprof.Address, mux)
}

func (s *Service) serveHTTP(name, addr string, h http.Handler) {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.Logger.Error("HTTP endpoint failed", zap.String("endpoint", name), zap.Error(err))
		}
	}()
	s.OnClose(func() { _ = srv.Close() })
}
