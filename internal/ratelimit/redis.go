package ratelimit

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed bucket.lua
var script string

type Redis struct{ client *redis.Client }

func New(addr, password string) *Redis {
	return &Redis{redis.NewClient(&redis.Options{
		Addr: addr, Password: password, MaxRetries: -1, DialTimeout: 300 * time.Millisecond,
		ReadTimeout: 300 * time.Millisecond, WriteTimeout: 300 * time.Millisecond,
		ContextTimeoutEnabled: true,
	})}
}

func (r *Redis) Close() error { return r.client.Close() }

func (r *Redis) Ready() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	return r.client.Ping(ctx).Err() == nil
}

// Take returns zero on admission or the number of seconds before retry.
func (r *Redis) Take(ctx context.Context, key string, capacity int, interval time.Duration) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return r.client.Eval(ctx, script, []string{"nexus:v1:" + key}, capacity, interval.Milliseconds()).Int64()
}
