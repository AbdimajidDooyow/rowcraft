// Package progress holds expendable, attempt-scoped measurements only.
package progress

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct{ client *redis.Client }

func Open(raw string) (*Cache, error) {
	opts, err := redis.ParseURL(raw)
	if err != nil {
		return nil, err
	}
	opts.DialTimeout = 150 * time.Millisecond
	opts.ReadTimeout = 150 * time.Millisecond
	opts.WriteTimeout = 150 * time.Millisecond
	opts.MaxRetries = -1
	opts.PoolSize = 4
	opts.ContextTimeoutEnabled = true
	return &Cache{redis.NewClient(opts)}, nil
}

func (c *Cache) Close() { c.client.Close() }

func key(id string, n int) string { return fmt.Sprintf("profile:v1:%s:%d", id, n) }

func (c *Cache) Report(ctx context.Context, id string, n, value int) {
	if c == nil {
		return
	}
	ctx, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	c.client.Set(ctx, key(id, n), value, time.Minute)
}

func (c *Cache) Read(ctx context.Context, id string, n int) int {
	if c == nil {
		return 0
	}
	ctx, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	value, err := c.client.Get(ctx, key(id, n)).Int()
	if err != nil || value < 0 || value >= 100 {
		return 0
	}
	return value
}
