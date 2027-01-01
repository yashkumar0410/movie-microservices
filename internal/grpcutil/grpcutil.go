// Package grpcutil contains helpers for gRPC clients and servers.
package grpcutil

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/rand"
	"os"
	"slices"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"movieexample.com/pkg/discovery"
)

// closeDelay leaves time for running requests before a connection to a removed instance is closed.
const closeDelay = 30 * time.Second

// Client keeps one gRPC connection to each instance of a service, and reuses it between requests.
type Client struct {
	serviceName string
	registry    discovery.Registry
	creds       credentials.TransportCredentials

	mu    sync.Mutex
	conns map[string]*grpc.ClientConn
}

// NewClient creates a client for the given service.
func NewClient(serviceName string, registry discovery.Registry, creds credentials.TransportCredentials) *Client {
	return &Client{serviceName: serviceName, registry: registry, creds: creds, conns: map[string]*grpc.ClientConn{}}
}

// Connection returns a shared connection to a random service instance. Callers must not close it.
func (c *Client) Connection(ctx context.Context) (*grpc.ClientConn, error) {
	addrs, err := c.registry.ServiceAddresses(ctx, c.serviceName)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, discovery.ErrNotFound
	}
	addr := addrs[rand.Intn(len(addrs))]

	c.mu.Lock()
	defer c.mu.Unlock()
	for a, conn := range c.conns {
		if !slices.Contains(addrs, a) {
			delete(c.conns, a)
			time.AfterFunc(closeDelay, func() { _ = conn.Close() })
		}
	}
	if conn, ok := c.conns[addr]; ok {
		return conn, nil
	}
	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(c.creds),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, err
	}
	c.conns[addr] = conn
	return conn, nil
}

// ServerCredentials returns TLS credentials, or insecure ones when no certificate is configured.
func ServerCredentials(certFile, keyFile string) (credentials.TransportCredentials, error) {
	if certFile == "" && keyFile == "" {
		return insecure.NewCredentials(), nil
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return credentials.NewTLS(&tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}), nil
}

// ClientCredentials returns credentials that trust the given CA, or insecure ones when it is not configured.
func ClientCredentials(caFile string) (credentials.TransportCredentials, error) {
	if caFile == "" {
		return insecure.NewCredentials(), nil
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("no certificates found in " + caFile)
	}
	return credentials.NewTLS(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}), nil
}
