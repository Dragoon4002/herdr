package api

import (
	"context"
	"sync"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/strategies"
)

const (
	PAPER_TIMEOUT = 30 * time.Second
	PAPER_TTL     = 10 * time.Minute
	DAY           = 24 * time.Hour
)

type paperStats struct {
	Days           int       `json:"days"`
	Trades         int       `json:"trades"`
	MaxDrawdownPct float64   `json:"max_drawdown_pct"`
	PnL            float64   `json:"pnl"`
	AsOf           time.Time `json:"as_of"`
	Error          string    `json:"error,omitempty"`
}

// ponytail: in-process cache, so each replica replays on its own; persist stats if the API scales out.
type paperCache struct {
	mu    sync.Mutex
	stats map[int64]paperStats
}

func (c *paperCache) get(id int64) (paperStats, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.stats[id]
	return s, ok && time.Since(s.AsOf) < PAPER_TTL
}

func (c *paperCache) put(id int64, s paperStats) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stats[id] = s
}

// Paper stats replay the strategy's signals through the SimExecutor since it was created.
func (h *handler) paper(ctx context.Context, rec strategies.Record) paperStats {
	if cached, ok := h.paperCache.get(rec.ID); ok {
		return cached
	}
	ctx, cancel := context.WithTimeout(ctx, PAPER_TIMEOUT)
	defer cancel()
	now := time.Now().UTC()
	stats := paperStats{Days: int(now.Sub(rec.CreatedAt) / DAY), AsOf: now}
	rep, err := h.Engine.Run(ctx, rec.Strategy, rec.CreatedAt, now)
	if err != nil {
		stats.Error = err.Error()
		return stats
	}
	stats.Trades, stats.MaxDrawdownPct, stats.PnL = rep.Trades, rep.MaxDrawdownPct, rep.PnLPct
	h.paperCache.put(rec.ID, stats)
	return stats
}
