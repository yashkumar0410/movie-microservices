//go:build cgo

package main

import (
	"movieexample.com/internal/config"
	"movieexample.com/rating/internal/controller/rating"
	"movieexample.com/rating/internal/ingester/kafka"
)

func newIngester(cfg *config.Config) (rating.Ingester, error) {
	if cfg.Kafka.Address == "" {
		return nil, nil
	}
	return kafka.NewIngester(cfg.Kafka.Address, cfg.Kafka.GroupID, cfg.Kafka.Topic)
}
