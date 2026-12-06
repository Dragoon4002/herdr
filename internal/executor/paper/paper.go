package paper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
	"github.com/snehendu098/herdr/internal/redisx"
)

// Matches the common SaucerSwap V2 pool tier so paper results are not flattered.
const FEE_BPS = 30

func SimulateOut(amountIn money.Amount, pxIn, pxOut *big.Rat, decimalsOut uint8, feeBps int64) money.Amount {
	gross := trade.QtyForUSD(trade.ValueUSD(amountIn, pxIn), decimalsOut, pxOut)
	return gross.MulBps(policy.MAX_BPS - feeBps)
}

// A paper overdraft fails the order instead of erroring: the ledger stays consistent and the agent is told.
func FillMarket(ctx context.Context, db policy.TxStarter, order ledger.Order, qtyOut money.Amount, pxOut string, lin policy.Lineage) error {
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		return ledger.ApplyFill(ctx, tx, order, ledger.Fill{QtyOut: qtyOut, Price: pxOut, Fee: money.FromUnits(new(big.Int), qtyOut.Decimals())}, lin)
	})
	if !errors.Is(err, ledger.ErrInsufficient) {
		return err
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return ledger.Fail(ctx, tx, order, err.Error(), lin) })
}

type Matcher struct {
	DB *pgxpool.Pool
}

func (m Matcher) Run(ctx context.Context, client *redis.Client) error {
	sub := redisx.SubscribeTicks(ctx, client, "*", "*")
	defer sub.Close()
	for {
		tick, err := sub.Next(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			slog.Warn("paper: tick", "err", err)
			continue
		}
		if _, err := m.OnTick(ctx, tick); err != nil {
			slog.Warn("paper: match", "asset", tick.Asset, "err", err)
		}
	}
}

func (m Matcher) OnTick(ctx context.Context, tick redisx.Tick) (int, error) {
	if _, err := trade.ParsePrice(tick.Px); err != nil {
		return 0, err
	}
	crossed, err := m.crossedOrders(ctx, tick.Asset, tick.Px)
	if err != nil {
		return 0, err
	}
	filled := 0
	for _, order := range crossed {
		err := m.fillLimit(ctx, order)
		if errors.Is(err, ledger.ErrNotFillable) {
			continue
		}
		if err != nil {
			return filled, err
		}
		filled++
	}
	return filled, nil
}

func (m Matcher) crossedOrders(ctx context.Context, asset, px string) ([]ledger.Order, error) {
	open, err := ledger.RestingLimits(ctx, m.DB, trade.Paper)
	if err != nil {
		return nil, err
	}
	var crossed []ledger.Order
	for _, o := range open {
		if crosses(o, asset, px) {
			crossed = append(crossed, o)
		}
	}
	return crossed, nil
}

func crosses(o ledger.Order, asset, px string) bool {
	tick, _ := new(big.Rat).SetString(px)
	limit, ok := new(big.Rat).SetString(*o.Price)
	if !ok || tick == nil {
		return false
	}
	if o.Side == trade.Buy {
		return o.AssetOut == asset && tick.Cmp(limit) <= 0
	}
	return o.AssetIn == asset && tick.Cmp(limit) >= 0
}

// Fills at the limit price, never better, so paper never beats what the book would give.
func (m Matcher) fillLimit(ctx context.Context, o ledger.Order) error {
	reg, err := tokens.Load(ctx, m.DB)
	if err != nil {
		return err
	}
	out, ok := reg[o.AssetOut]
	if !ok {
		return fmt.Errorf("paper: unknown token %s", o.AssetOut)
	}
	limit, _ := trade.ParsePrice(*o.Price)
	pxIn, pxOut := big.NewRat(1, 1), limit
	if o.Side == trade.Sell {
		pxIn, pxOut = limit, big.NewRat(1, 1)
	}
	qty := SimulateOut(o.Action().AmountIn(), pxIn, pxOut, out.Decimals, FEE_BPS)
	return FillMarket(ctx, m.DB, o, qty, pxOut.FloatString(8), policy.SourceLineage(o.Source))
}
