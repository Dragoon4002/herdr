package redisx

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/redis/go-redis/v9"
)

type TickSubscription struct{ pubsub *redis.PubSub }

// Pattern parts accept "*" wildcards, e.g. ("*", "HBAR") for every venue.
func SubscribeTicks(ctx context.Context, client *redis.Client, venue, asset string) *TickSubscription {
	pubsub := client.PSubscribe(ctx, TickChannel(venue, asset))
	_, _ = pubsub.Receive(ctx)
	return &TickSubscription{pubsub: pubsub}
}

func (s *TickSubscription) Next(ctx context.Context) (Tick, error) {
	msg, err := s.pubsub.ReceiveMessage(ctx)
	if err != nil {
		return Tick{}, fmt.Errorf("redisx: receive: %w", err)
	}
	var tick Tick
	if err := json.Unmarshal([]byte(msg.Payload), &tick); err != nil {
		return Tick{}, fmt.Errorf("redisx: decode tick: %w", err)
	}
	return tick, nil
}

func (s *TickSubscription) Close() error { return s.pubsub.Close() }
