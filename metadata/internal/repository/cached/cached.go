// Package cached adds an in-memory cache in front of a metadata repository.
package cached

import (
	"context"
	"sync"
	"time"

	"movieexample.com/metadata/pkg/model"
)

const ttl = time.Minute

type repository interface {
	Get(ctx context.Context, id string) (*model.Metadata, error)
	Put(ctx context.Context, id string, m *model.Metadata) error
}

type entry struct {
	m       *model.Metadata
	expires time.Time
}

// Repository caches records for a short time. Each service instance has its own
// cache, so an update made by another instance is visible once the entry expires.
type Repository struct {
	repo repository
	mu   sync.Mutex
	data map[string]entry
}

// New creates a cache in front of repo.
func New(repo repository) *Repository {
	return &Repository{repo: repo, data: map[string]entry{}}
}

// Get returns movie metadata from the cache, or from the repository on a cache miss.
func (r *Repository) Get(ctx context.Context, id string) (*model.Metadata, error) {
	r.mu.Lock()
	e, ok := r.data[id]
	r.mu.Unlock()
	if ok && time.Now().Before(e.expires) {
		return e.m, nil
	}
	m, err := r.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	r.store(id, m)
	return m, nil
}

// Put writes movie metadata to the repository and then to the cache.
func (r *Repository) Put(ctx context.Context, id string, m *model.Metadata) error {
	if err := r.repo.Put(ctx, id, m); err != nil {
		return err
	}
	r.store(id, m)
	return nil
}

func (r *Repository) store(id string, m *model.Metadata) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[id] = entry{m, time.Now().Add(ttl)}
}
