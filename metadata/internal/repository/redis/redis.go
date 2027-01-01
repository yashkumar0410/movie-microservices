// Package redis adds a Redis cache in front of a metadata repository.
// The cache is shared by all instances of the metadata service.
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"movieexample.com/metadata/pkg/model"
)

const (
	ttl       = 5 * time.Minute
	keyPrefix = "metadata:"
)

type store interface {
	Get(ctx context.Context, id string) (*model.Metadata, error)
	Put(ctx context.Context, id string, m *model.Metadata) error
}

// Repository caches movie metadata in Redis. When Redis is unavailable,
// requests go to the underlying repository.
type Repository struct {
	repo   store
	client *redis.Client
	logger *zap.Logger
}

// New creates a Redis cache in front of repo.
func New(repo store, logger *zap.Logger, addr string, password string) *Repository {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		// A slow cache is worse than no cache, so give up quickly.
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
		MaxRetries:   1,
	})
	return &Repository{repo: repo, client: client, logger: logger}
}

// Get returns movie metadata from Redis, or from the repository on a cache miss.
func (r *Repository) Get(ctx context.Context, id string) (*model.Metadata, error) {
	data, err := r.client.Get(ctx, keyPrefix+id).Bytes()
	if err == nil {
		var m model.Metadata
		if err = json.Unmarshal(data, &m); err == nil {
			return &m, nil
		}
	}
	if !errors.Is(err, redis.Nil) {
		r.logger.Warn("Failed to read from the cache", zap.String("id", id), zap.Error(err))
	}

	m, err := r.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if data, err = json.Marshal(m); err == nil {
		err = r.client.Set(ctx, keyPrefix+id, data, ttl).Err()
	}
	if err != nil {
		r.logger.Warn("Failed to write to the cache", zap.String("id", id), zap.Error(err))
	}
	return m, nil
}

// Put writes movie metadata to the repository and removes the old version from Redis.
func (r *Repository) Put(ctx context.Context, id string, m *model.Metadata) error {
	if err := r.repo.Put(ctx, id, m); err != nil {
		return err
	}
	if err := r.client.Del(ctx, keyPrefix+id).Err(); err != nil {
		// The old version stays visible until it expires.
		r.logger.Warn("Failed to remove an entry from the cache", zap.String("id", id), zap.Error(err))
	}
	return nil
}

// Close closes the Redis connections.
func (r *Repository) Close() error { return r.client.Close() }
