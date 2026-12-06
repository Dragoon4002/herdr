package approvals

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
	StatusExpired  = "expired"

	SWEEP_INTERVAL = 15 * time.Second
	columns        = `id, action, decision_id, status, expires_at, created_at, mode`
)

var (
	ErrNotPending = errors.New("approvals: not pending")
	ErrExpired    = errors.New("approvals: expired")
)

type Approval struct {
	ID         int64        `json:"id"`
	Action     trade.Action `json:"action"`
	DecisionID *int64       `json:"decision_id"`
	Status     string       `json:"status"`
	ExpiresAt  time.Time    `json:"expires_at"`
	CreatedAt  time.Time    `json:"created_at"`
	Mode       *trade.Mode  `json:"mode"`
}

func Create(ctx context.Context, tx pgx.Tx, a trade.Action, mode trade.Mode, expiresAt time.Time, lin policy.Lineage) (Approval, error) {
	approval, err := scan(tx.QueryRow(ctx, `INSERT INTO exec.approvals (action, decision_id, status, expires_at, mode)
		VALUES ($1, $2, 'pending', $3, $4) RETURNING `+columns, a, a.DecisionID, expiresAt, mode))
	if err != nil {
		return Approval{}, fmt.Errorf("approvals: create: %w", err)
	}
	return approval, publish(ctx, tx, events.ApprovalPending, approval, "", lin)
}

func List(ctx context.Context, q policy.DBTX, status string) ([]Approval, error) {
	rows, err := q.Query(ctx, `SELECT `+columns+` FROM exec.approvals WHERE ($1 = '' OR status = $1) ORDER BY id DESC LIMIT 200`, status)
	if err != nil {
		return nil, fmt.Errorf("approvals: list: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Approval, error) { return scan(row) })
}

// An approval past its deadline is final: it expires instead of executing late.
func Decide(ctx context.Context, db policy.TxStarter, id int64, approve bool, now time.Time) (Approval, error) {
	var approval Approval
	var expired bool
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		approval, err = scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM exec.approvals WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return fmt.Errorf("approvals: load %d: %w", id, err)
		}
		if approval.Status != StatusPending {
			return ErrNotPending
		}
		expired = !now.Before(approval.ExpiresAt)
		return settle(ctx, tx, &approval, decisionStatus(approve, expired))
	})
	if err == nil && expired {
		err = ErrExpired
	}
	return approval, err
}

// Reopen undoes an approval whose execution errored before any order existed, so the human can retry.
func Reopen(ctx context.Context, q policy.DBTX, id int64) error {
	_, err := q.Exec(ctx, `UPDATE exec.approvals SET status = 'pending' WHERE id = $1 AND status = 'approved'`, id)
	if err != nil {
		return fmt.Errorf("approvals: reopen: %w", err)
	}
	return nil
}

// BoundAction pins the action to the approval's mode so a mode flip since the request is denied.
func (a Approval) BoundAction() trade.Action {
	action := a.Action
	if a.Mode != nil {
		action.Mode = *a.Mode
	}
	return action
}

func decisionStatus(approve, expired bool) string {
	switch {
	case expired:
		return StatusExpired
	case approve:
		return StatusApproved
	}
	return StatusRejected
}

func settle(ctx context.Context, tx pgx.Tx, approval *Approval, status string) error {
	if _, err := tx.Exec(ctx, `UPDATE exec.approvals SET status = $2 WHERE id = $1`, approval.ID, status); err != nil {
		return fmt.Errorf("approvals: settle: %w", err)
	}
	approval.Status = status
	if status == StatusApproved {
		return nil
	}
	lin, err := policy.LineageOf(ctx, tx, approval.Action)
	if err != nil {
		return err
	}
	return publish(ctx, tx, events.ApprovalTimeout, *approval, status, lin)
}

func ExpireDue(ctx context.Context, db policy.TxStarter, now time.Time) (int, error) {
	expired := 0
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+columns+` FROM exec.approvals
			WHERE status = 'pending' AND expires_at <= $1 FOR UPDATE SKIP LOCKED`, now)
		if err != nil {
			return fmt.Errorf("approvals: due: %w", err)
		}
		due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Approval, error) { return scan(row) })
		if err != nil {
			return fmt.Errorf("approvals: due: %w", err)
		}
		for i := range due {
			if err := settle(ctx, tx, &due[i], StatusExpired); err != nil {
				return err
			}
		}
		expired = len(due)
		return nil
	})
	return expired, err
}

func RunExpiry(ctx context.Context, db policy.TxStarter) {
	ticker := time.NewTicker(SWEEP_INTERVAL)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if _, err := ExpireDue(ctx, db, now); err != nil {
				slog.Warn("approvals: expiry sweep", "err", err)
			}
		}
	}
}

func publish(ctx context.Context, tx pgx.Tx, typ string, a Approval, reason string, lin policy.Lineage) error {
	draft := events.Draft{Source: policy.SOURCE, Type: typ, Severity: events.Warn, Payload: map[string]any{
		"approval_id": a.ID, "action": a.Action, "decision_id": a.DecisionID, "expires_at": a.ExpiresAt, "reason": reason}}
	_, err := events.Publish(ctx, tx, lin.Apply(draft))
	return err
}

func scan(row pgx.Row) (Approval, error) {
	var a Approval
	err := row.Scan(&a.ID, &a.Action, &a.DecisionID, &a.Status, &a.ExpiresAt, &a.CreatedAt, &a.Mode)
	return a, err
}
