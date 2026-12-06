package redisx

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Fixed-window counter shared by every service hitting the same provider.
type RateLimiter struct {
	Client   *redis.Client
	Provider string
	Limit    int64
	Window   time.Duration
}

func (r RateLimiter) Allow(ctx context.Context) (bool, error) {
	window := time.Now().UnixNano() / int64(r.Window)
	key := "rl:" + r.Provider + ":" + strconv.FormatInt(window, 10)
	pipe := r.Client.TxPipeline()
	count := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, r.Window)
	if _, err := pipe.Exec(ctx); err != nil {
		return false, fmt.Errorf("redisx: rate limit: %w", err)
	}
	return count.Val() <= r.Limit, nil
}
