package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	StatusSubmitted = "submitted"
	StatusOpen      = "open"
	StatusStale     = "stale"
	StatusFilled    = "filled"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusMoved     = "moved"
	StatusDenied    = "denied"
	StatusPending   = "pending_approval"
)

const orderColumns = `id, venue, type, side, asset_in, asset_out, amount::text, decimals, price::text, status,
	venue_ref, mode, decision_id, source, created_at`

var ErrNotFound = errors.New("ledger: order not found")

type Order struct {
	ID         int64      `json:"id"`
	Venue      string     `json:"venue"`
	Type       string     `json:"type"`
	Side       string     `json:"side"`
	AssetIn    string     `json:"asset_in"`
	AssetOut   string     `json:"asset_out"`
	Amount     string     `json:"amount"`
	Decimals   int16      `json:"decimals"`
	Price      *string    `json:"price"`
	Status     string     `json:"status"`
	VenueRef   *string    `json:"venue_ref"`
	Mode       trade.Mode `json:"mode"`
	DecisionID *int64     `json:"decision_id"`
	Source     string     `json:"source"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (o Order) Action() trade.Action {
	a := trade.Action{Type: o.Type, Venue: o.Venue, AssetIn: o.AssetIn, AssetOut: o.AssetOut, Amount: o.Amount,
		Decimals: uint8(o.Decimals), DecisionID: o.DecisionID, Source: o.Source, OrderID: &o.ID}
	if o.Price != nil {
		a.Price = *o.Price
	}
	return a
}

func CreateOrder(ctx context.Context, tx pgx.Tx, a trade.Action, mode trade.Mode, status string) (Order, error) {
	var price *string
	if a.Price != "" {
		price = &a.Price
	}
	row := tx.QueryRow(ctx, `INSERT INTO exec.orders (venue, type, side, asset_in, asset_out, amount, decimals, price,
		status, mode, decision_id, source) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING `+orderColumns,
		a.Venue, a.Type, a.Side(), a.AssetIn, a.AssetOut, a.Amount, a.Decimals, price, status, mode, a.DecisionID, a.Source)
	order, err := scanOrder(row)
	if err != nil {
		return Order{}, fmt.Errorf("ledger: create order: %w", err)
	}
	return order, nil
}

func GetOrder(ctx context.Context, q policy.DBTX, id int64) (Order, error) {
	order, err := scanOrder(q.QueryRow(ctx, `SELECT `+orderColumns+` FROM exec.orders WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	return order, err
}

// Row lock keeps a fill, cancel or move from racing on the same order.
func LockOrder(ctx context.Context, tx pgx.Tx, id int64) (Order, error) {
	order, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM exec.orders WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	return order, err
}

func ListOrders(ctx context.Context, q policy.DBTX, status string, mode trade.Mode) ([]Order, error) {
	rows, err := q.Query(ctx, `SELECT `+orderColumns+` FROM exec.orders
		WHERE ($1 = '' OR status = $1) AND ($2 = '' OR mode::text = $2) ORDER BY id DESC LIMIT 500`, status, string(mode))
	if err != nil {
		return nil, fmt.Errorf("ledger: list orders: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Order])
}

func RestingLimits(ctx context.Context, q policy.DBTX, mode trade.Mode) ([]Order, error) {
	rows, err := q.Query(ctx, `SELECT `+orderColumns+` FROM exec.orders
		WHERE mode = $1 AND status IN ('open', 'stale') AND type IN ('limit_place', 'stock_limit') AND price IS NOT NULL
		ORDER BY id`, mode)
	if err != nil {
		return nil, fmt.Errorf("ledger: resting limits: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Order])
}

func SetStatus(ctx context.Context, q policy.DBTX, id int64, status string) error {
	if _, err := q.Exec(ctx, `UPDATE exec.orders SET status = $2 WHERE id = $1`, id, status); err != nil {
		return fmt.Errorf("ledger: set status: %w", err)
	}
	return nil
}

func SetVenueRef(ctx context.Context, q policy.DBTX, id int64, ref string) error {
	if _, err := q.Exec(ctx, `UPDATE exec.orders SET venue_ref = $2 WHERE id = $1`, id, ref); err != nil {
		return fmt.Errorf("ledger: set venue ref: %w", err)
	}
	return nil
}

func Fail(ctx context.Context, tx pgx.Tx, order Order, reason string, cause *events.Event) error {
	if err := SetStatus(ctx, tx, order.ID, StatusFailed); err != nil {
		return err
	}
	return publish(ctx, tx, events.OrderFailed, events.Warn, map[string]any{
		"order_id": order.ID, "mode": order.Mode, "venue": order.Venue, "reason": reason}, cause)
}

func publish(ctx context.Context, tx pgx.Tx, typ, severity string, payload any, cause *events.Event) error {
	draft := events.Draft{Source: policy.SOURCE, Type: typ, Severity: severity, Payload: payload}
	if cause != nil {
		draft = draft.CausedBy(*cause)
	}
	_, err := events.Publish(ctx, tx, draft)
	return err
}

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Venue, &o.Type, &o.Side, &o.AssetIn, &o.AssetOut, &o.Amount, &o.Decimals, &o.Price,
		&o.Status, &o.VenueRef, &o.Mode, &o.DecisionID, &o.Source, &o.CreatedAt)
	return o, err
}
