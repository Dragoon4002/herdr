package marketdata

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/redisx"
)

const STALE_CHECK_INTERVAL = 10 * time.Second

// StaleWatch emits data.stale when a price key that was live expires, once per fresh-to-stale transition.
type StaleWatch struct {
	DB     *pgxpool.Pool
	Redis  *redis.Client
	Assets []string
	Venues []string
	mu     sync.Mutex
	live   map[string]bool
}

type staleFeed struct {
	Asset string `json:"asset"`
	Venue string `json:"venue"`
}

func (s *StaleWatch) Run(ctx context.Context) error {
	var errs []error
	for _, venue := range s.Venues {
		for _, asset := range s.Assets {
			errs = append(errs, s.check(ctx, staleFeed{asset, venue}))
		}
	}
	return errors.Join(errs...)
}

func (s *StaleWatch) check(ctx context.Context, feed staleFeed) error {
	_, err := redisx.LatestPrice(ctx, s.Redis, feed.Venue, feed.Asset)
	isStale := errors.Is(err, redisx.ErrStale)
	if err != nil && !isStale {
		return err
	}
	key := redisx.PriceKey(feed.Venue, feed.Asset)
	if !isStale || !s.wasLive(key) {
		s.setLive(key, !isStale)
		return nil
	}
	if err := s.publish(ctx, feed); err != nil {
		return err
	}
	s.setLive(key, false)
	return nil
}

func (s *StaleWatch) wasLive(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.live[key]
}

func (s *StaleWatch) setLive(key string, live bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		s.live = map[string]bool{}
	}
	s.live[key] = live
}

func (s *StaleWatch) publish(ctx context.Context, feed staleFeed) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: EVENT_SOURCE, Type: events.DataStale, Severity: events.Warn, Payload: feed})
		return err
	})
}
