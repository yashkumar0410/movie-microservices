package consul

import (
	"context"
	"errors"

	"github.com/hashicorp/consul/api"
	"go.uber.org/zap"
)

const sessionTTL = "10s"

// LockProvider defines a Consul-based lock provider.
type LockProvider struct {
	client    *api.Client
	logger    *zap.Logger
	sessionID string
	done      chan struct{}
}

// NewLockProvider creates a Consul-based lock provider.
func NewLockProvider(logger *zap.Logger, addr string) (*LockProvider, error) {
	config := api.DefaultConfig()
	config.Address = addr
	client, err := api.NewClient(config)
	if err != nil {
		return nil, err
	}
	sessionID, _, err := client.Session().Create(&api.SessionEntry{
		TTL: sessionTTL, // The lock expires if this instance stops renewing its session.
	}, nil)
	if err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		if err := client.Session().RenewPeriodic(sessionTTL, sessionID, nil, done); err != nil {
			logger.Error("Failed to renew the lock session", zap.Error(err))
		}
	}()
	return &LockProvider{client, logger, sessionID, done}, nil
}

// Acquire acquires a lock for the given key. If successful, it returns a function that releases the lock.
func (p *LockProvider) Acquire(ctx context.Context, key string) (bool, func() error, error) {
	kvPair := &api.KVPair{
		Key:     key,
		Value:   []byte("locked"),
		Session: p.sessionID,
	}
	p.logger.Info("Acquiring a lock", zap.String("key", key), zap.String("sessionID", p.sessionID))
	acquired, _, err := p.client.KV().Acquire(kvPair, nil)
	if err != nil {
		return false, nil, err
	}
	if !acquired {
		return false, nil, errors.New("failed to acquire lock")
	}
	return true, func() error {
		return releaseLock(p, key, p.sessionID, kvPair)
	}, nil
}

// Close closes the lock provider.
func (p *LockProvider) Close() error {
	close(p.done)
	p.logger.Info("Destroying a session", zap.String("sessionID", p.sessionID))
	_, err := p.client.Session().Destroy(p.sessionID, nil)
	return err
}

func releaseLock(p *LockProvider, key string, sessionID string, kvPair *api.KVPair) error {
	p.logger.Info("Releasing a lock", zap.String("key", key), zap.String("sessionID", sessionID))
	_, _, err := p.client.KV().Release(kvPair, nil)
	return err
}
