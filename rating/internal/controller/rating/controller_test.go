package rating

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"movieexample.com/rating/internal/repository/memory"
	"movieexample.com/rating/pkg/model"
)

type fakeIngester []model.RatingEvent

func (f fakeIngester) Ingest(context.Context) (chan model.RatingEvent, error) {
	ch := make(chan model.RatingEvent, len(f))
	for _, e := range f {
		ch <- e
	}
	close(ch)
	return ch, nil
}

func event(user string, value int, typ model.RatingEventType) model.RatingEvent {
	return model.RatingEvent{UserID: model.UserID(user), RecordID: "1", RecordType: "movie",
		Value: model.RatingValue(value), ProviderID: "test", EventType: typ}
}

func TestStartIngestion(t *testing.T) {
	ctx := context.Background()
	c := New(memory.New(), fakeIngester{
		event("a", 5, model.RatingEventTypePut),
		event("b", 9, model.RatingEventTypePut), // Out of range: must be skipped.
		event("c", 1, model.RatingEventTypeDelete),
		event("d", 1, model.RatingEventTypePut),
		event("d", 2, model.RatingEventTypePut), // Replaces the previous rating of the same user.
	})
	assert.NoError(t, c.StartIngestion(ctx))
	got, err := c.GetAggregatedRating(ctx, "1", "movie")
	assert.NoError(t, err)
	assert.Equal(t, 3.5, got)
}

func TestGetAggregatedRatingNotFound(t *testing.T) {
	_, err := New(memory.New(), nil).GetAggregatedRating(context.Background(), "1", "movie")
	assert.ErrorIs(t, err, ErrNotFound)
}
