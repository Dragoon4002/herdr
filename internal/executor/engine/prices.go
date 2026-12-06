package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/redisx"
)

type PriceSource interface {
	Price(ctx context.Context, asset string, venues []string) riskgate.Price
}

type Quoter interface {
	QuoteOut(ctx context.Context, a trade.Action) (*money.Amount, error)
}

type RedisPrices struct {
	Client *redis.Client
	Now    func() time.Time
}

// First fresh tick wins; a tick older than the key TTL is treated as stale even if the key lingers.
func (r RedisPrices) Price(ctx context.Context, asset string, venues []string) riskgate.Price {
	for _, venue := range venues {
		tick, err := redisx.LatestPrice(ctx, r.Client, venue, asset)
		if err != nil || r.Now().Sub(tick.TS) > redisx.PRICE_TTL {
			continue
		}
		if px, err := trade.ParsePrice(tick.Px); err == nil {
			return riskgate.Price{Px: px}
		}
	}
	return riskgate.Price{Stale: true}
}

type MarketQuoter struct {
	BaseURL string
	HTTP    *http.Client
}

type quoteResponse struct {
	AmountOut   string `json:"amount_out"`
	DecimalsOut uint8  `json:"decimals_out"`
}

func (q MarketQuoter) QuoteOut(ctx context.Context, a trade.Action) (*money.Amount, error) {
	query := url.Values{"venue": {a.Venue}, "in": {a.AssetIn}, "out": {a.AssetOut}, "amount": {a.Amount}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, q.BaseURL+"/quote?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := q.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("engine: quote: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("engine: quote status %d", resp.StatusCode)
	}
	var body quoteResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("engine: decode quote: %w", err)
	}
	amount, err := trade.Units(body.AmountOut, body.DecimalsOut)
	return &amount, err
}

var errNoPrice = errors.New("engine: no fresh price")

func priceOf(p riskgate.Price) (*big.Rat, error) {
	if p.Stale || p.Px == nil {
		return nil, errNoPrice
	}
	return p.Px, nil
}
