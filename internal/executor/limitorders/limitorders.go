package limitorders

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	// venue_ref links every replacement to the first order, so chase bounds survive restarts without new columns.
	CHASE_PREFIX = "chase:"
	STALE_AFTER  = 15 * time.Minute
)

var ErrNotOpen = errors.New("limitorders: order is not an open limit order")

type MoveResult struct {
	Order     ledger.Order `json:"order"`
	Cancelled bool         `json:"cancelled"`
	Reason    string       `json:"reason,omitempty"`
}

func Move(ctx context.Context, db policy.TxStarter, orderID int64, newPrice string, l policy.Limits) (MoveResult, error) {
	if _, err := trade.ParsePrice(newPrice); err != nil {
		return MoveResult{}, err
	}
	var result MoveResult
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		order, err := lockOpen(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if reason, err := chaseViolation(ctx, tx, order, newPrice, l); err != nil || reason != "" {
			result = MoveResult{Order: order, Cancelled: true, Reason: reason}
			return errors.Join(err, cancelStale(ctx, tx, &result.Order, reason))
		}
		result.Order, err = replace(ctx, tx, order, newPrice)
		return err
	})
	return result, err
}

func Cancel(ctx context.Context, db policy.TxStarter, orderID int64) (ledger.Order, error) {
	var order ledger.Order
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		if order, err = lockOpen(ctx, tx, orderID); err != nil {
			return err
		}
		order.Status = ledger.StatusCancelled
		return ledger.SetStatus(ctx, tx, order.ID, ledger.StatusCancelled)
	})
	return order, err
}

func lockOpen(ctx context.Context, tx pgx.Tx, id int64) (ledger.Order, error) {
	order, err := ledger.LockOrder(ctx, tx, id)
	if err != nil {
		return ledger.Order{}, err
	}
	resting := order.Status == ledger.StatusOpen || order.Status == ledger.StatusStale
	if !resting || order.Price == nil {
		return ledger.Order{}, fmt.Errorf("%w: #%d is %s", ErrNotOpen, id, order.Status)
	}
	return order, nil
}

func chaseViolation(ctx context.Context, tx pgx.Tx, order ledger.Order, newPrice string, l policy.Limits) (string, error) {
	root := rootID(order)
	var moves int64
	var rootPrice string
	err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM exec.orders WHERE venue_ref = $2),
		(SELECT price::text FROM exec.orders WHERE id = $1)`, root, CHASE_PREFIX+strconv.FormatInt(root, 10)).Scan(&moves, &rootPrice)
	if err != nil {
		return "", fmt.Errorf("limitorders: chase state: %w", err)
	}
	if moves+1 > l.ChaseMaxMoves {
		return fmt.Sprintf("chase limit: %d moves already (max %d)", moves, l.ChaseMaxMoves), nil
	}
	if distance := distanceBps(rootPrice, newPrice); distance.Cmp(big.NewRat(l.ChaseMaxDistanceBps, 1)) > 0 {
		return fmt.Sprintf("chase limit: %s bps from original %s (max %d)", distance.FloatString(0), rootPrice, l.ChaseMaxDistanceBps), nil
	}
	return "", nil
}

func rootID(order ledger.Order) int64 {
	if order.VenueRef != nil && strings.HasPrefix(*order.VenueRef, CHASE_PREFIX) {
		if id, err := strconv.ParseInt(strings.TrimPrefix(*order.VenueRef, CHASE_PREFIX), 10, 64); err == nil {
			return id
		}
	}
	return order.ID
}

func distanceBps(from, to string) *big.Rat {
	a, _ := new(big.Rat).SetString(from)
	b, _ := new(big.Rat).SetString(to)
	if a == nil || b == nil || a.Sign() == 0 {
		return big.NewRat(policy.MAX_BPS, 1)
	}
	gap := new(big.Rat).Abs(new(big.Rat).Sub(b, a))
	return gap.Mul(gap.Quo(gap, a), big.NewRat(policy.MAX_BPS, 1))
}

func replace(ctx context.Context, tx pgx.Tx, order ledger.Order, newPrice string) (ledger.Order, error) {
	if err := ledger.SetStatus(ctx, tx, order.ID, ledger.StatusMoved); err != nil {
		return ledger.Order{}, err
	}
	action := order.Action()
	action.Type, action.Price, action.OrderID = order.Type, newPrice, nil
	moved, err := ledger.CreateOrder(ctx, tx, action, order.Mode, ledger.StatusOpen)
	if err != nil {
		return ledger.Order{}, err
	}
	ref := CHASE_PREFIX + strconv.FormatInt(rootID(order), 10)
	moved.VenueRef = &ref
	return moved, ledger.SetVenueRef(ctx, tx, moved.ID, ref)
}

func cancelStale(ctx context.Context, tx pgx.Tx, order *ledger.Order, reason string) error {
	order.Status = ledger.StatusCancelled
	if err := ledger.SetStatus(ctx, tx, order.ID, ledger.StatusCancelled); err != nil {
		return err
	}
	return publishStale(ctx, tx, *order, reason)
}

func publishStale(ctx context.Context, tx pgx.Tx, order ledger.Order, reason string) error {
	draft := events.Draft{Source: policy.SOURCE, Type: events.OrderStale, Severity: events.Warn,
		Payload: map[string]any{"order_id": order.ID, "mode": order.Mode, "price": order.Price, "status": order.Status, "reason": reason}}
	_, err := events.Publish(ctx, tx, policy.SourceLineage(order.Source).Apply(draft))
	return err
}

// Flags each far-from-market order once; moving or cancelling it is left to the agent or the user.
func MarkStale(ctx context.Context, db policy.TxStarter, now time.Time, l policy.Limits, price ledger.PriceFunc) (int, error) {
	marked := 0
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		for _, mode := range []trade.Mode{trade.Paper, trade.Live} {
			n, err := markMode(ctx, tx, mode, now, l, price)
			if err != nil {
				return err
			}
			marked += n
		}
		return nil
	})
	return marked, err
}

func markMode(ctx context.Context, tx pgx.Tx, mode trade.Mode, now time.Time, l policy.Limits, price ledger.PriceFunc) (int, error) {
	resting, err := ledger.RestingLimits(ctx, tx, mode)
	if err != nil {
		return 0, err
	}
	marked := 0
	for _, o := range resting {
		if !isStale(o, now, l, price) {
			continue
		}
		o.Status = ledger.StatusStale
		if err := ledger.SetStatus(ctx, tx, o.ID, ledger.StatusStale); err != nil {
			return marked, err
		}
		if err := publishStale(ctx, tx, o, "limit far from market"); err != nil {
			return marked, err
		}
		marked++
	}
	return marked, nil
}

func isStale(o ledger.Order, now time.Time, l policy.Limits, price ledger.PriceFunc) bool {
	if o.Status != ledger.StatusOpen || now.Sub(o.CreatedAt) < STALE_AFTER {
		return false
	}
	px, ok := price(o.Action().TradedAsset())
	if !ok {
		return false
	}
	return distanceBps(*o.Price, px.FloatString(8)).Cmp(big.NewRat(l.ChaseMaxDistanceBps, 1)) > 0
}
