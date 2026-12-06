package redisx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const PRICE_TTL = 30 * time.Second

var ErrStale = errors.New("redisx: price missing or stale")

type Tick struct {
	Asset string    `json:"asset"`
	Venue string    `json:"venue"`
	Px    string    `json:"px"`
	TS    time.Time `json:"ts"`
	Src   string    `json:"src"`
}

func TickChannel(venue, asset string) string     { return "tick." + venue + "." + asset }
func BookChannel(venue, pair string) string      { return "book." + venue + "." + pair }
func FundingChannel(venue, symbol string) string { return "funding." + venue + "." + symbol }
func PriceKey(venue, asset string) string        { return "px:" + venue + ":" + asset }

func PublishTick(ctx context.Context, client *redis.Client, tick Tick) error {
	body, err := json.Marshal(tick)
	if err != nil {
		return fmt.Errorf("redisx: marshal tick: %w", err)
	}
	pipe := client.TxPipeline()
	pipe.Set(ctx, PriceKey(tick.Venue, tick.Asset), body, PRICE_TTL)
	pipe.Publish(ctx, TickChannel(tick.Venue, tick.Asset), body)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redisx: publish tick: %w", err)
	}
	return nil
}

func LatestPrice(ctx context.Context, client *redis.Client, venue, asset string) (Tick, error) {
	body, err := client.Get(ctx, PriceKey(venue, asset)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Tick{}, ErrStale
	}
	if err != nil {
		return Tick{}, fmt.Errorf("redisx: latest price: %w", err)
	}
	var tick Tick
	if err := json.Unmarshal(body, &tick); err != nil {
		return Tick{}, fmt.Errorf("redisx: decode price: %w", err)
	}
	return tick, nil
}
