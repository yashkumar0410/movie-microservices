package memory

import (
	"context"
	"sync"

	"movieexample.com/rating/internal/repository"
	"movieexample.com/rating/pkg/model"
)

// Repository defines a rating repository.
type Repository struct {
	mu   sync.RWMutex
	data map[model.RecordType]map[model.RecordID]map[model.UserID]model.Rating
}

// New creates a new memory repository.
func New() *Repository {
	return &Repository{data: map[model.RecordType]map[model.RecordID]map[model.UserID]model.Rating{}}
}

// Get retrieves all ratings for a given record.
func (r *Repository) Get(ctx context.Context, recordID model.RecordID, recordType model.RecordType) ([]model.Rating, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ratings := r.data[recordType][recordID]
	if len(ratings) == 0 {
		return nil, repository.ErrNotFound
	}
	res := make([]model.Rating, 0, len(ratings))
	for _, rating := range ratings {
		res = append(res, rating)
	}
	return res, nil
}

// Put sets the rating of a user for a given record.
func (r *Repository) Put(ctx context.Context, recordID model.RecordID, recordType model.RecordType, rating *model.Rating) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data[recordType] == nil {
		r.data[recordType] = map[model.RecordID]map[model.UserID]model.Rating{}
	}
	if r.data[recordType][recordID] == nil {
		r.data[recordType][recordID] = map[model.UserID]model.Rating{}
	}
	r.data[recordType][recordID][rating.UserID] = *rating
	return nil
}
