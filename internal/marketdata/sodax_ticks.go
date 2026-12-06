package marketdata

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/redisx"
)

const (
	STOCK_PROBE_USD = 10
	USDC_SYMBOL     = "USDC"
)

// Stocks have no CEX feed, so their price is the SODAX USDC quote for a small probe.
type SodaxTicks struct {
	Sodax   SodaxSource
	DB      *pgxpool.Pool
	Limiter redisx.RateLimiter
}

func (s SodaxTicks) Ticks(ctx context.Context, assets []string) ([]redisx.Tick, error) {
	usdc, err := findToken(ctx, s.DB, USDC_SYMBOL)
	if err != nil {
		return nil, err
	}
	var ticks []redisx.Tick
	for _, asset := range assets {
		tick, err := s.tick(ctx, usdc, asset)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return ticks, err
		}
		ticks = append(ticks, tick)
	}
	return ticks, nil
}

func (s SodaxTicks) tick(ctx context.Context, usdc TokenRow, asset string) (redisx.Tick, error) {
	address, decimals, err := s.stock(ctx, asset)
	if err != nil {
		return redisx.Tick{}, err
	}
	if ok, err := s.Limiter.Allow(ctx); err != nil || !ok {
		return redisx.Tick{}, fmt.Errorf("sodax ticks: rate limited: %v", err)
	}
	probe := new(big.Rat).Mul(big.NewRat(STOCK_PROBE_USD, 1), pow10(int(usdc.Decimals)))
	quoted, err := s.Sodax.Quote(ctx, usdc.EVMAddress, address, probe.Num().String())
	if err != nil {
		return redisx.Tick{}, fmt.Errorf("sodax ticks %s: %w", asset, err)
	}
	out, ok := new(big.Rat).SetString(quoted)
	if !ok || out.Sign() <= 0 {
		return redisx.Tick{}, fmt.Errorf("sodax ticks %s: bad quote %q", asset, quoted)
	}
	px := new(big.Rat).Quo(new(big.Rat).Mul(big.NewRat(STOCK_PROBE_USD, 1), pow10(decimals)), out)
	return redisx.Tick{Asset: asset, Venue: VenueSodax, Px: decimalString(px), TS: time.Now().UTC(), Src: SRC_REST}, nil
}

func (s SodaxTicks) stock(ctx context.Context, asset string) (address string, decimals int, err error) {
	err = s.DB.QueryRow(ctx, `SELECT evm_address, decimals FROM market.sodax_tokens WHERE symbol = $1 AND kind = 'stock'`,
		asset).Scan(&address, &decimals)
	return address, decimals, err
}
