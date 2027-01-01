package redis

import (
	"context"
	"os"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"movieexample.com/metadata/internal/repository"
	"movieexample.com/metadata/internal/repository/memory"
	"movieexample.com/metadata/pkg/model"
)

// countingRepository counts reads, to show which requests reach the database.
type countingRepository struct {
	*memory.Repository
	reads int
}

func (r *countingRepository) Get(ctx context.Context, id string) (*model.Metadata, error) {
	r.reads++
	return r.Repository.Get(ctx, id)
}

// TestCache uses the server at REDIS_TEST_ADDRESS, or an in-process fake when it is not set.
func TestCache(t *testing.T) {
	addr := os.Getenv("REDIS_TEST_ADDRESS")
	if addr == "" {
		addr = miniredis.RunT(t).Addr()
	}
	ctx := context.Background()
	db := &countingRepository{Repository: memory.New()}
	// Two service instances that share the database and the cache.
	a := New(db, zap.NewNop(), addr, "")
	defer a.Close()
	b := New(db, zap.NewNop(), addr, "")
	defer b.Close()
	assert.NoError(t, a.client.Del(ctx, keyPrefix+"1", keyPrefix+"unknown").Err())

	_, err := a.Get(ctx, "unknown")
	assert.ErrorIs(t, err, repository.ErrNotFound)

	old := &model.Metadata{ID: "1", Title: "Old title", Description: "Description", Director: "Director"}
	assert.NoError(t, a.Put(ctx, "1", old))
	db.reads = 0
	for _, r := range []*Repository{a, b, a} {
		got, err := r.Get(ctx, "1")
		assert.NoError(t, err)
		assert.Equal(t, old, got)
	}
	assert.Equal(t, 1, db.reads, "only the first request reads the database")
	assert.Equal(t, ttl, a.client.TTL(ctx, keyPrefix+"1").Val().Round(ttl))

	assert.NoError(t, b.Put(ctx, "1", &model.Metadata{ID: "1", Title: "New title"}))
	got, err := a.Get(ctx, "1")
	assert.NoError(t, err)
	assert.Equal(t, "New title", got.Title, "an update is visible to all instances")
}

func TestRedisUnavailable(t *testing.T) {
	ctx := context.Background()
	r := New(memory.New(), zap.NewNop(), "localhost:1", "")
	defer r.Close()
	assert.NoError(t, r.Put(ctx, "1", &model.Metadata{ID: "1"}))
	got, err := r.Get(ctx, "1")
	assert.NoError(t, err)
	assert.Equal(t, "1", got.ID)
}
