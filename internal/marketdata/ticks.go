package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	VenueBinance     = "binance"
	VenueHyperliquid = "hyperliquid"
	VenueSaucerSwap  = "saucerswap"
	VenueSodax       = "sodax"
	USDT_SUFFIX      = "USDT"
	SRC_REST         = "rest"
)

type TickSource interface {
	Ticks(ctx context.Context, assets []string) ([]redisx.Tick, error)
}

type Binance struct {
	SpotURL    string
	FuturesURL string
	HTTP       *http.Client
}

func (b Binance) Ticks(ctx context.Context, assets []string) ([]redisx.Tick, error) {
	symbols, _ := json.Marshal(binanceSymbols(assets))
	var rows []struct{ Symbol, Price string }
	endpoint := b.SpotURL + "/api/v3/ticker/price?symbols=" + url.QueryEscape(string(symbols))
	if err := getJSON(ctx, b.HTTP, endpoint, &rows); err != nil {
		return nil, fmt.Errorf("binance: %w", err)
	}
	now := time.Now().UTC()
	ticks := make([]redisx.Tick, 0, len(rows))
	for _, row := range rows {
		asset := strings.TrimSuffix(row.Symbol, USDT_SUFFIX)
		ticks = append(ticks, redisx.Tick{Asset: asset, Venue: VenueBinance, Px: row.Price, TS: now, Src: SRC_REST})
	}
	return ticks, nil
}

func binanceSymbols(assets []string) []string {
	symbols := make([]string, len(assets))
	for i, asset := range assets {
		symbols[i] = asset + USDT_SUFFIX
	}
	return symbols
}

type Hyperliquid struct {
	URL  string
	HTTP *http.Client
}

func (h Hyperliquid) Ticks(ctx context.Context, assets []string) ([]redisx.Tick, error) {
	var mids map[string]string
	if err := postJSON(ctx, h.HTTP, h.URL+"/info", map[string]string{"type": "allMids"}, &mids); err != nil {
		return nil, fmt.Errorf("hyperliquid: %w", err)
	}
	now := time.Now().UTC()
	var ticks []redisx.Tick
	for coin, px := range mids {
		if slices.Contains(assets, coin) {
			ticks = append(ticks, redisx.Tick{Asset: coin, Venue: VenueHyperliquid, Px: px, TS: now, Src: SRC_REST})
		}
	}
	return ticks, nil
}

func publishTicks(ctx context.Context, rdb *redis.Client, source TickSource, assets []string) error {
	ticks, err := source.Ticks(ctx, assets)
	if err != nil {
		return err
	}
	for _, tick := range ticks {
		if err := redisx.PublishTick(ctx, rdb, tick); err != nil {
			return err
		}
	}
	return nil
}

func pollTicks(ctx context.Context, rdb *redis.Client, source TickSource, assets []string, every time.Duration) {
	runEvery(ctx, every, func(ctx context.Context) error { return publishTicks(ctx, rdb, source, assets) })
}

// Each job logs and keeps going: one flaky upstream must not stop the loop.
func runEvery(ctx context.Context, every time.Duration, job func(context.Context) error) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := job(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("marketdata: job failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
