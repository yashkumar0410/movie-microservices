//go:build !cgo

package main

import (
	"errors"

	"movieexample.com/internal/config"
	"movieexample.com/rating/internal/controller/rating"
)

// The Kafka client library needs cgo. Without it, the service builds and runs with ingestion off.
func newIngester(cfg *config.Config) (rating.Ingester, error) {
	if cfg.Kafka.Address != "" {
		return nil, errors.New("kafka is configured, but this binary was built without cgo")
	}
	return nil, nil
}
