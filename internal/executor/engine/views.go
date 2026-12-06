package engine

import (
	"context"
	"math/big"
	"time"

	"github.com/snehendu098/herdr/internal/executor/audit"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const HOURS_PER_DAY = 24

type Cash struct {
	Asset    string `json:"asset"`
	Amount   string `json:"amount"`
	Decimals int16  `json:"decimals"`
}

type PositionView struct {
	Asset    string  `json:"asset"`
	Qty      string  `json:"qty"`
	Decimals int16   `json:"decimals"`
	AvgCost  string  `json:"avg_cost"`
	Px       *string `json:"px"`
	PnL      *string `json:"pnl"`
}

type Portfolio struct {
	Mode      trade.Mode     `json:"mode"`
	Cash      []Cash         `json:"cash"`
	Positions []PositionView `json:"positions"`
	Equity    string         `json:"equity"`
}

type PaperStats struct {
	Days   int    `json:"days"`
	Trades int    `json:"trades"`
	Equity string `json:"equity"`
}

func (e *Engine) Mode(ctx context.Context) (trade.Mode, error) { return policy.CurrentMode(ctx, e.DB) }

func (e *Engine) Portfolio(ctx context.Context, mode trade.Mode) (Portfolio, error) {
	prices := e.priceCache(ctx, trade.VenueSaucerSwap)
	positions, err := e.positions(ctx, mode)
	if err != nil {
		return Portfolio{}, err
	}
	view := Portfolio{Mode: mode, Cash: []Cash{}, Positions: []PositionView{}, Equity: ledger.Equity(positions, prices.fn).String()}
	for _, p := range positions {
		if trade.IsStable(p.Asset) {
			view.Cash = append(view.Cash, Cash{Asset: p.Asset, Amount: p.Qty, Decimals: p.Decimals})
			continue
		}
		view.Positions = append(view.Positions, positionView(p, prices))
	}
	return view, nil
}

func positionView(p ledger.Position, prices *priceCache) PositionView {
	view := PositionView{Asset: p.Asset, Qty: p.Qty, Decimals: p.Decimals, AvgCost: p.AvgCost}
	px, ok := prices.fn(p.Asset)
	if !ok {
		return view
	}
	avg, _ := new(big.Rat).SetString(p.AvgCost)
	pxText := priceString(px)
	pnl := trade.ValueUSD(p.Amount(), new(big.Rat).Sub(px, avg)).String()
	view.Px, view.PnL = &pxText, &pnl
	return view
}

func (e *Engine) PaperStats(ctx context.Context) (PaperStats, error) {
	var first *time.Time
	var trades int
	err := e.DB.QueryRow(ctx, `SELECT min(created_at), count(*) FILTER (WHERE status = 'filled')
		FROM exec.orders WHERE mode = 'paper'`).Scan(&first, &trades)
	if err != nil {
		return PaperStats{}, err
	}
	stats := PaperStats{Trades: trades}
	if first != nil {
		stats.Days = int(e.Now().Sub(*first).Hours() / HOURS_PER_DAY)
	}
	port, err := e.Portfolio(ctx, trade.Paper)
	stats.Equity = port.Equity
	return stats, err
}

func (e *Engine) Pause(ctx context.Context, by string) error {
	return policy.SetPaused(ctx, e.DB, true, by)
}

func (e *Engine) Resume(ctx context.Context, by string) error {
	return policy.SetPaused(ctx, e.DB, false, by)
}

func (e *Engine) LogDecision(ctx context.Context, rec audit.Record) (audit.Entry, error) {
	if e.Audit == nil {
		return audit.Entry{}, ErrLiveUnavailable
	}
	return e.Audit.Write(ctx, rec)
}
