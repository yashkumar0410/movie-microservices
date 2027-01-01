// Package static provides a service registry with fixed addresses, for running without Consul.
package static

import (
	"context"

	"movieexample.com/pkg/discovery"
)

// Registry is a service registry with a fixed, hard-coded set of addresses.
type Registry struct {
	addrs map[string][]string
}

// NewRegistry creates a registry from a service name -> addresses map.
func NewRegistry(addrs map[string][]string) *Registry {
	return &Registry{addrs: addrs}
}

// Register does nothing: the addresses are fixed.
func (r *Registry) Register(ctx context.Context, instanceID string, serviceName string, hostPort string) error {
	return nil
}

// Deregister does nothing: the addresses are fixed.
func (r *Registry) Deregister(ctx context.Context, instanceID string, serviceName string) error {
	return nil
}

// ServiceAddresses returns the fixed addresses of the given service.
func (r *Registry) ServiceAddresses(ctx context.Context, serviceName string) ([]string, error) {
	addrs := r.addrs[serviceName]
	if len(addrs) == 0 {
		return nil, discovery.ErrNotFound
	}
	return addrs, nil
}

// ReportHealthyState does nothing: there are no health checks.
func (r *Registry) ReportHealthyState(instanceID string, serviceName string) error {
	return nil
}
