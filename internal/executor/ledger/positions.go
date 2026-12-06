package ledger

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

const (
	PAPER_CASH_ASSET    = "USDC"
	PAPER_CASH_DECIMALS = 6
)

var (
	ErrInsufficient = errors.New("ledger: insufficient balance")
	ErrNotFillable  = errors.New("ledger: order is not fillable")
)

type Fill struct {
	QtyOut money.Amount
	Price  string
	Fee    money.Amount
	TxID   string
	TxURL  string
}

type Position struct {
	Asset    string     `json:"asset"`
	Mode     trade.Mode `json:"mode"`
	Qty      string     `json:"qty"`
	Decimals int16      `json:"decimals"`
	AvgCost  string     `json:"avg_cost"`
}

func (p Position) Amount() money.Amount {
	a, _ := trade.Units(p.Qty, uint8(p.Decimals))
	return a
}

type PriceFunc func(asset string) (*big.Rat, bool)

func SeedPaper(ctx context.Context, q policy.DBTX, balance money.Amount) error {
	units := money.FromUnits(balance.Units(), balance.Decimals())
	_, err := q.Exec(ctx, `INSERT INTO exec.positions (asset, mode, qty, decimals, avg_cost)
		SELECT $1, 'paper', $2, $3, 1 WHERE NOT EXISTS (SELECT 1 FROM exec.positions WHERE mode = 'paper')`,
		PAPER_CASH_ASSET, units.Units().String(), PAPER_CASH_DECIMALS)
	if err != nil {
		return fmt.Errorf("ledger: seed paper: %w", err)
	}
	return nil
}

// Idempotent per order; a moved, cancelled or failed order can never fill.
func ApplyFill(ctx context.Context, tx pgx.Tx, order Order, fill Fill, lin policy.Lineage) error {
	locked, err := LockOrder(ctx, tx, order.ID)
	if err != nil || locked.Status == StatusFilled {
		return err
	}
	if !fillable(locked.Status) {
		return fmt.Errorf("%w: order %d is %s", ErrNotFillable, order.ID, locked.Status)
	}
	if err := debit(ctx, tx, order); err != nil {
		return err
	}
	if err := credit(ctx, tx, order, fill); err != nil {
		return err
	}
	if err := insertFill(ctx, tx, order, fill); err != nil {
		return err
	}
	if err := SetStatus(ctx, tx, order.ID, StatusFilled); err != nil {
		return err
	}
	return publishFill(ctx, tx, order, fill, lin)
}

func fillable(status string) bool {
	switch status {
	case StatusSubmitted, StatusOpen, StatusStale, StatusUnknown:
		return true
	}
	return false
}

// Live balances are owned by the chain, so the ledger clamps instead of refusing.
func debit(ctx context.Context, tx pgx.Tx, order Order) error {
	tag, err := tx.Exec(ctx, `UPDATE exec.positions SET qty = GREATEST(qty - $3::numeric, 0)
		WHERE asset = $1 AND mode = $2 AND (mode = 'live' OR qty >= $3::numeric)`,
		order.AssetIn, order.Mode, order.Amount)
	if err != nil {
		return fmt.Errorf("ledger: debit: %w", err)
	}
	if tag.RowsAffected() == 0 && order.Mode == trade.Paper {
		return fmt.Errorf("%w: %s", ErrInsufficient, order.AssetIn)
	}
	return nil
}

func credit(ctx context.Context, tx pgx.Tx, order Order, fill Fill) error {
	_, err := tx.Exec(ctx, `INSERT INTO exec.positions (asset, mode, qty, decimals, avg_cost) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (asset, mode) DO UPDATE SET
			avg_cost = CASE WHEN exec.positions.qty + EXCLUDED.qty > 0
				THEN (exec.positions.qty * exec.positions.avg_cost + EXCLUDED.qty * EXCLUDED.avg_cost) / (exec.positions.qty + EXCLUDED.qty)
				ELSE EXCLUDED.avg_cost END,
			qty = exec.positions.qty + EXCLUDED.qty`,
		order.AssetOut, order.Mode, fill.QtyOut.Units().String(), fill.QtyOut.Decimals(), fill.Price)
	if err != nil {
		return fmt.Errorf("ledger: credit: %w", err)
	}
	return nil
}

func insertFill(ctx context.Context, tx pgx.Tx, order Order, fill Fill) error {
	var txID *string
	if fill.TxID != "" {
		txID = &fill.TxID
	}
	_, err := tx.Exec(ctx, `INSERT INTO exec.fills (order_id, qty, price, fee, tx_id, mode) VALUES ($1, $2, $3, $4, $5, $6)`,
		order.ID, fill.QtyOut.Units().String(), fill.Price, fill.Fee.Units().String(), txID, order.Mode)
	if err != nil {
		return fmt.Errorf("ledger: insert fill: %w", err)
	}
	return nil
}

func publishFill(ctx context.Context, tx pgx.Tx, order Order, fill Fill, lin policy.Lineage) error {
	payload := map[string]any{
		"order_id": order.ID, "mode": order.Mode, "venue": order.Venue, "asset_in": order.AssetIn,
		"asset_out": order.AssetOut, "amount_in": order.Amount, "qty_out": fill.QtyOut.Units().String(),
		"decimals_out": fill.QtyOut.Decimals(), "price": fill.Price, "tx_id": fill.TxID, "decision_id": order.DecisionID,
	}
	if fill.TxURL != "" {
		payload["tx_url"] = fill.TxURL
	}
	err := publish(ctx, tx, events.OrderFilled, events.Info, payload, lin)
	if err != nil {
		return err
	}
	return publish(ctx, tx, events.PositionChanged, events.Info, map[string]any{
		"mode": order.Mode, "assets": []string{order.AssetIn, order.AssetOut}, "order_id": order.ID}, lin)
}

func Positions(ctx context.Context, q policy.DBTX, mode trade.Mode) ([]Position, error) {
	rows, err := q.Query(ctx, `SELECT asset, mode, qty::text, decimals, avg_cost::text FROM exec.positions
		WHERE mode = $1 ORDER BY asset`, mode)
	if err != nil {
		return nil, fmt.Errorf("ledger: positions: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Position])
}

func Holdings(ctx context.Context, q policy.DBTX, mode trade.Mode) (map[string]money.Amount, error) {
	positions, err := Positions(ctx, q, mode)
	if err != nil {
		return nil, err
	}
	holdings := make(map[string]money.Amount, len(positions))
	for _, p := range positions {
		holdings[p.Asset] = p.Amount()
	}
	return holdings, nil
}

// Missing market prices fall back to average cost so equity never silently drops an asset.
func Equity(positions []Position, price PriceFunc) money.Amount {
	total := trade.USD("0")
	for _, p := range positions {
		total, _ = total.Add(trade.ValueUSD(p.Amount(), markPrice(p, price)))
	}
	return total
}

func markPrice(p Position, price PriceFunc) *big.Rat {
	if trade.IsStable(p.Asset) {
		return big.NewRat(1, 1)
	}
	if px, ok := price(p.Asset); ok {
		return px
	}
	avg, ok := new(big.Rat).SetString(p.AvgCost)
	if !ok {
		return new(big.Rat)
	}
	return avg
}

// Orders keep no notional, so non-stable inputs are valued at today's price.
func SpentToday(ctx context.Context, q policy.DBTX, mode trade.Mode, now time.Time, price PriceFunc) (money.Amount, error) {
	dayStart := now.UTC().Truncate(24 * time.Hour)
	rows, err := q.Query(ctx, `SELECT asset_in, mode, amount::text, decimals, '0' FROM exec.orders
		WHERE mode = $1 AND side = 'buy' AND created_at >= $2 AND status NOT IN ('denied', 'cancelled', 'moved')
		AND NOT (status = 'failed' AND (mode = 'paper' OR reconciled_at IS NOT NULL))`,
		mode, dayStart)
	if err != nil {
		return money.Amount{}, fmt.Errorf("ledger: spent today: %w", err)
	}
	spends, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Position])
	if err != nil {
		return money.Amount{}, fmt.Errorf("ledger: spent today: %w", err)
	}
	return Equity(spends, price), nil
}

func RecentDenials(ctx context.Context, q policy.DBTX, since time.Time) ([]riskgate.Decision, error) {
	rows, err := q.Query(ctx, `
		SELECT asset_in, asset_out, created_at FROM exec.orders WHERE status = 'denied' AND created_at >= $1
		UNION ALL
		SELECT asset_in, asset_out, now() FROM exec.orders
		WHERE status = 'unknown' OR (status = 'failed' AND mode = 'live' AND reconciled_at IS NULL)
		UNION ALL
		SELECT action->>'asset_in', action->>'asset_out', CASE WHEN status = 'expired' THEN expires_at ELSE created_at END
		FROM exec.approvals WHERE status IN ('rejected', 'expired') AND expires_at >= $1`, since)
	if err != nil {
		return nil, fmt.Errorf("ledger: recent denials: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (riskgate.Decision, error) {
		var a trade.Action
		var at time.Time
		err := row.Scan(&a.AssetIn, &a.AssetOut, &at)
		return riskgate.Decision{Asset: a.TradedAsset(), Side: a.Side(), At: at}, err
	})
}
