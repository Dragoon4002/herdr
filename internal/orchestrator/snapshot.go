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
	SNAPSHOT_BAR      = time.Hour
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
	AsOf    *time.Time      `json:"as_of,omitempty"`
}

// snapshot reads the market as of asOf (zero = now); a replay sees only candles closed and news published by then.
func (p *Pipeline) snapshot(ctx context.Context, asset, kind string, asOf time.Time) (Snapshot, error) {
	end := asOf
	if end.IsZero() {
		end = time.Now()
	}
	candles, err := p.Market.History(ctx, asset, SNAPSHOT_TF, end.Add(-SNAPSHOT_LOOKBACK), asOf)
	if err != nil {
		return Snapshot{}, err
	}
	candles = closedBy(candles, asOf)
	if len(candles) == 0 {
		return Snapshot{}, errNoCandles
	}
	news, _ := p.Market.News(ctx, asset, end.Add(-NEWS_LOOKBACK))
	s := Snapshot{Asset: asset, Kind: kind, Candles: candles, News: publishedBy(news, asOf)}
	if !asOf.IsZero() {
		s.AsOf = &asOf
		return s, nil
	}
	p.addLiveFeeds(ctx, &s)
	return s, nil
}

// addLiveFeeds attaches present-day data a replay must never see; the Herdr venue fills at the oracle, so h-tokens have no pools.
func (p *Pipeline) addLiveFeeds(ctx context.Context, s *Snapshot) {
	s.Price = p.optional(ctx, "/price", url.Values{"asset": {s.Asset}})
	s.Funding = p.optional(ctx, "/funding", url.Values{"symbol": {s.Asset}})
	if !isHToken(s.Asset) {
		s.Pools = p.optional(ctx, "/pools", url.Values{"pair": {s.Asset + "-" + QUOTE_ASSET}})
	}
	if s.Kind == KindStock && !isHToken(s.Asset) {
		s.Equity = p.optional(ctx, "/equity", url.Values{"ticker": {s.Asset}})
	}
}

func closedBy(candles []svc.Candle, asOf time.Time) []svc.Candle {
	if asOf.IsZero() {
		return candles
	}
	out := []svc.Candle{}
	for _, c := range candles {
		if !c.TS.Add(SNAPSHOT_BAR).After(asOf) {
			out = append(out, c)
		}
	}
	return out
}

// publishedBy drops undated news in a replay too, since its time cannot be proven.
func publishedBy(news []svc.NewsItem, asOf time.Time) []svc.NewsItem {
	if asOf.IsZero() {
		return news
	}
	out := []svc.NewsItem{}
	for _, n := range news {
		if !n.TS.IsZero() && !n.TS.After(asOf) {
			out = append(out, n)
		}
	}
	return out
}

// livePrice is the current price for sizing a replayed decision that acts now.
func (p *Pipeline) livePrice(ctx context.Context, asset string) float64 {
	var px struct {
		Px json.Number `json:"px"`
	}
	if json.Unmarshal(p.optional(ctx, "/price", url.Values{"asset": {asset}}), &px) != nil {
		return 0
	}
	v, _ := px.Px.Float64()
	return v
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

// marketStats precomputes the numbers analysts would otherwise eyeball from raw candles, so reports cite them and prompts stay small.
type marketStats struct {
	Last        float64 `json:"last"`
	Chg24hPct   float64 `json:"chg_24h_pct"`
	Chg7dPct    float64 `json:"chg_7d_pct"`
	RSI14       float64 `json:"rsi14"`
	SMA20       float64 `json:"sma20"`
	SMA50       float64 `json:"sma50"`
	ATR14       float64 `json:"atr14"`
	High21d     float64 `json:"high_21d"`
	Low21d      float64 `json:"low_21d"`
	FromHighPct float64 `json:"from_21d_high_pct"`
}

func statsOf(candles []svc.Candle) marketStats {
	closes := make([]float64, len(candles))
	high, low := 0.0, math.MaxFloat64
	for i, c := range candles {
		closes[i] = parseFloat(c.C)
		high, low = math.Max(high, parseFloat(c.H)), math.Min(low, parseFloat(c.L))
	}
	last := closes[len(closes)-1]
	return marketStats{
		Last: sig(last), Chg24hPct: round2(change(closes, 24)), Chg7dPct: round2(change(closes, 168)), RSI14: round2(rsi(closes, 14)),
		SMA20: sig(sma(closes, 20)), SMA50: sig(sma(closes, 50)), ATR14: sig(atr(candles, ATR_PERIOD)),
		High21d: sig(high), Low21d: sig(low), FromHighPct: round2(pct(last-high, high)),
	}
}

func change(closes []float64, bars int) float64 {
	from := closes[max(0, len(closes)-1-bars)]
	return pct(closes[len(closes)-1]-from, from)
}

func sma(closes []float64, n int) float64 {
	window := closes[max(0, len(closes)-n):]
	var sum float64
	for _, c := range window {
		sum += c
	}
	return sum / float64(len(window))
}

func rsi(closes []float64, n int) float64 {
	var gain, loss float64
	for i := max(1, len(closes)-n); i < len(closes); i++ {
		d := closes[i] - closes[i-1]
		gain, loss = gain+math.Max(d, 0), loss+math.Max(-d, 0)
	}
	if loss == 0 {
		return 100
	}
	return 100 - 100/(1+gain/loss)
}

func sig(v float64) float64 {
	out, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
