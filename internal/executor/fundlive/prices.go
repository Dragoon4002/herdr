package fundlive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/fund"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	ORACLE_MAX_AGE = 1800 * time.Second
	VENUE_FEE_BPS  = 10
)

var errNoHPrice = errors.New("fundlive: no fresh price")

// h-tokens track Hyperliquid (stocks via xyz perps, crypto too); market data publishes those ticks under these venues.
var marketVenues = []string{"hyperliquid", "binance"}

// h-tokens mirror real markets: prefer the market-data tick, fall back to the on-chain oracle.
type Prices struct {
	Next engine.PriceSource
	Desk *Desk
}

func (p Prices) Price(ctx context.Context, asset string, venues []string) riskgate.Price {
	if trade.IsStable(asset) {
		return riskgate.Price{Px: big.NewRat(1, 1)}
	}
	tok, ok := p.Desk.Tokens.Token(asset)
	if !ok {
		return p.Next.Price(ctx, asset, venues)
	}
	withMarket := append(slices.Clone(marketVenues), venues...)
	for _, symbol := range []string{asset, strings.TrimPrefix(asset, "h")} {
		if px := p.Next.Price(ctx, symbol, withMarket); !px.Stale && px.Px != nil {
			return px
		}
	}
	return p.oracle(ctx, tok)
}

func (p Prices) oracle(ctx context.Context, tok fund.Token) riskgate.Price {
	px, updated, err := p.Desk.Chain.Price(ctx, common.HexToAddress(tok.Address))
	if err != nil || px.Sign() <= 0 || p.Desk.Now().Sub(updated) > ORACLE_MAX_AGE {
		return riskgate.Price{Stale: true}
	}
	return riskgate.Price{Px: new(big.Rat).SetFrac(px, new(big.Int).Exp(big.NewInt(10), big.NewInt(fund.USD_DECIMALS), nil))}
}

// The venue quote reverts on stale oracle prices, so the gate quotes off-chain at market and the real quote follows the sync.
type Quotes struct {
	Next   engine.Quoter
	Prices engine.PriceSource
	Desk   *Desk
}

func (q Quotes) QuoteOut(ctx context.Context, a trade.Action) (*money.Amount, error) {
	if a.Venue != trade.VenueHerdr {
		return q.Next.QuoteOut(ctx, a)
	}
	out, err := q.Desk.token(a.AssetOut)
	if err != nil {
		return nil, err
	}
	pxIn, pxOut := q.Prices.Price(ctx, a.AssetIn, nil), q.Prices.Price(ctx, a.AssetOut, nil)
	if pxIn.Stale || pxOut.Stale || pxIn.Px == nil || pxOut.Px == nil {
		return nil, errNoHPrice
	}
	qty := OffchainQuote(a.AmountIn(), pxIn.Px, pxOut.Px, out.Decimals)
	return &qty, nil
}

func OffchainQuote(amountIn money.Amount, pxIn, pxOut *big.Rat, decimalsOut uint8) money.Amount {
	value := trade.ValueUSD(amountIn, pxIn)
	return trade.QtyForUSD(value, decimalsOut, pxOut).MulBps(trade.BPS - VENUE_FEE_BPS)
}

type MarketSync struct {
	BaseURL string
	HTTP    *http.Client
}

func (m MarketSync) Sync(ctx context.Context, symbols []string) error {
	body, _ := json.Marshal(map[string]any{"symbols": symbols})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.BaseURL+"/pricebot/sync", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("pricebot sync: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("pricebot sync: status %d", resp.StatusCode)
	}
	return nil
}
