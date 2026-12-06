package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	SNAPSHOT_TF       = "1h"
	SNAPSHOT_LOOKBACK = 21 * 24 * time.Hour
	NEWS_LOOKBACK     = 48 * time.Hour
	ATR_PERIOD        = 14
	ATR_MULTIPLE      = 2.0
	QUOTE_ASSET       = "USDC"
)

var errNoCandles = errors.New("orchestrator: no candles for asset")

type Snapshot struct {
	Asset   string          `json:"asset"`
	Kind    string          `json:"kind"`
	Price   json.RawMessage `json:"price,omitempty"`
	Candles []svc.Candle    `json:"candles"`
	News    []svc.NewsItem  `json:"news"`
	Funding json.RawMessage `json:"funding,omitempty"`
	Pools   json.RawMessage `json:"pools,omitempty"`
	Equity  json.RawMessage `json:"equity,omitempty"`
}

func (p *Pipeline) snapshot(ctx context.Context, asset, kind string) (Snapshot, error) {
	candles, err := p.Market.History(ctx, asset, SNAPSHOT_TF, time.Now().Add(-SNAPSHOT_LOOKBACK), time.Time{})
	if err != nil {
		return Snapshot{}, err
	}
	if len(candles) == 0 {
		return Snapshot{}, errNoCandles
	}
	news, _ := p.Market.News(ctx, asset, time.Now().Add(-NEWS_LOOKBACK))
	s := Snapshot{Asset: asset, Kind: kind, Candles: candles, News: news}
	s.Price = p.optional(ctx, "/price", url.Values{"asset": {asset}})
	s.Funding = p.optional(ctx, "/funding", url.Values{"symbol": {asset}})
	s.Pools = p.optional(ctx, "/pools", url.Values{"pair": {asset + "-" + QUOTE_ASSET}})
	if kind == KindStock {
		s.Equity = p.optional(ctx, "/equity", url.Values{"ticker": {asset}})
	}
	return s, nil
}

// optional data degrades to absent; the committee is told what is missing rather than blocked.
func (p *Pipeline) optional(ctx context.Context, path string, q url.Values) json.RawMessage {
	raw, err := p.Market.Raw(ctx, path, q)
	if err != nil {
		return nil
	}
	return raw
}

func (s Snapshot) hash() string {
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s Snapshot) cacheKey() string {
	h := sha256.New()
	for _, n := range s.News {
		h.Write([]byte(n.ID))
	}
	last := s.Candles[len(s.Candles)-1].TS.UTC().Format(time.RFC3339)
	return s.Asset + "|" + last + "|" + hex.EncodeToString(h.Sum(nil))
}

func (s Snapshot) lastClose() float64 {
	return parseFloat(s.Candles[len(s.Candles)-1].C)
}

func atr(candles []svc.Candle, period int) float64 {
	if len(candles) < 2 {
		return 0
	}
	start := max(1, len(candles)-period)
	var sum float64
	for i := start; i < len(candles); i++ {
		high, low, prevClose := parseFloat(candles[i].H), parseFloat(candles[i].L), parseFloat(candles[i-1].C)
		sum += math.Max(high-low, math.Max(math.Abs(high-prevClose), math.Abs(low-prevClose)))
	}
	return sum / float64(len(candles)-start)
}

func (s Snapshot) atrStop() string {
	stop := s.lastClose() - ATR_MULTIPLE*atr(s.Candles, ATR_PERIOD)
	if stop <= 0 {
		return ""
	}
	return strconv.FormatFloat(stop, 'g', 8, 64)
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
