package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/monitor-api/internal/model"
	"github.com/redis/go-redis/v9"
)

const (
	statusOverviewCacheKey = "pulseguard:status:overview"
	targetsUpdatedChannel  = "pulseguard:targets:updated"
)

// Cache abstracts Redis caching and pub-sub notification operations.
type Cache interface {
	Ping(ctx context.Context) error
	GetStatusOverview(ctx context.Context) (*model.StatusOverview, error)
	SetStatusOverview(ctx context.Context, overview model.StatusOverview, ttl time.Duration) error
	InvalidateStatusOverview(ctx context.Context) error
	NotifyTargetsUpdated(ctx context.Context) error
	Close() error
}

// RedisCache implements Cache backed by go-redis/v9.
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache creates a Redis client and checks connectivity.
func NewRedisCache(ctx context.Context, addr, password string) (*RedisCache, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           0,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}

	return &RedisCache{client: client}, nil
}

func (r *RedisCache) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *RedisCache) GetStatusOverview(ctx context.Context) (*model.StatusOverview, error) {
	raw, err := r.client.Get(ctx, statusOverviewCacheKey).Bytes()
	if err != nil {
		return nil, err
	}
	var overview model.StatusOverview
	if err := json.Unmarshal(raw, &overview); err != nil {
		return nil, err
	}
	return &overview, nil
}

func (r *RedisCache) SetStatusOverview(ctx context.Context, overview model.StatusOverview, ttl time.Duration) error {
	payload, err := json.Marshal(overview)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, statusOverviewCacheKey, payload, ttl).Err()
}

func (r *RedisCache) InvalidateStatusOverview(ctx context.Context) error {
	return r.client.Del(ctx, statusOverviewCacheKey).Err()
}

func (r *RedisCache) NotifyTargetsUpdated(ctx context.Context) error {
	return r.client.Publish(ctx, targetsUpdatedChannel, time.Now().UTC().Format(time.RFC3339)).Err()
}

func (r *RedisCache) Close() error {
	return r.client.Close()
}
