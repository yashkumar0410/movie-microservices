package grpcutil

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/credentials/insecure"
	"movieexample.com/pkg/discovery/memory"
)

func TestConnectionIsReused(t *testing.T) {
	ctx := context.Background()
	registry := memory.NewRegistry()
	c := NewClient("rating", registry, insecure.NewCredentials())

	_, err := c.Connection(ctx)
	assert.Error(t, err, "no instances")

	assert.NoError(t, registry.Register(ctx, "rating-1", "rating", "localhost:1"))
	first, err := c.Connection(ctx)
	assert.NoError(t, err)
	second, err := c.Connection(ctx)
	assert.NoError(t, err)
	assert.Same(t, first, second)

	// The instance is replaced by another one.
	assert.NoError(t, registry.Deregister(ctx, "rating-1", "rating"))
	assert.NoError(t, registry.Register(ctx, "rating-2", "rating", "localhost:2"))
	third, err := c.Connection(ctx)
	assert.NoError(t, err)
	assert.NotSame(t, first, third)
	assert.Len(t, c.conns, 1)
}
