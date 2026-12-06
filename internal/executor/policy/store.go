package policy

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/snehendu098/herdr/internal/events"
)

const SOURCE = "executor"

// Runtime state shares exec.limits so no new migration is needed; the prefix keeps it out of the limits API.
const STATE_PREFIX = "_state."

var (
	ErrNotPending   = errors.New("policy: change is not pending")
	ErrLimitChanged = errors.New("policy: limit changed since this request; it was rejected, propose again")
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type TxStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Change struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Old       *string   `json:"old"`
	New       string    `json:"new"`
	By        string    `json:"by"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Proposal struct {
	Applied Values   `json:"applied"`
	Pending []Change `json:"pending"`
}

func Load(ctx context.Context, q DBTX) (Values, error) {
	rows, err := q.Query(ctx, `SELECT key, value FROM exec.limits WHERE key NOT LIKE '\_state.%'`)
	if err != nil {
		return nil, fmt.Errorf("policy: load: %w", err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ K, V string }])
	if err != nil {
		return nil, fmt.Errorf("policy: load: %w", err)
	}
	values := Defaults()
	for _, row := range stored {
		if _, known := specs[row.K]; known {
			values[row.K] = row.V
		}
	}
	return values, nil
}

func LoadLimits(ctx context.Context, q DBTX) (Limits, error) {
	values, err := Load(ctx, q)
	if err != nil {
		return Limits{}, err
	}
	return Parse(values)
}

func Propose(ctx context.Context, db TxStarter, changes map[string]string, by string) (Proposal, error) {
	if err := validateAll(changes); err != nil {
		return Proposal{}, err
	}
	result := Proposal{Applied: Values{}}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		current, err := lockedLoad(ctx, tx)
		if err != nil {
			return err
		}
		for _, key := range sortedKeys(changes) {
			if err := proposeOne(ctx, tx, &result, key, current[key], changes[key], by); err != nil {
				return err
			}
		}
		return publishLimits(ctx, tx, result, by)
	})
	return result, err
}

func validateAll(changes map[string]string) error {
	if len(changes) == 0 {
		return fmt.Errorf("%w: no changes", ErrInvalidLimit)
	}
	for key, value := range changes {
		if err := ValidateChange(key, value); err != nil {
			return err
		}
	}
	return nil
}

// Serialise concurrent proposals so classification always sees the value it replaces.
func lockedLoad(ctx context.Context, tx pgx.Tx) (Values, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('exec.limits'))`); err != nil {
		return nil, fmt.Errorf("policy: lock: %w", err)
	}
	return Load(ctx, tx)
}

func proposeOne(ctx context.Context, tx pgx.Tx, result *Proposal, key, old, new, by string) error {
	direction, err := Classify(key, old, new)
	if err != nil || direction == Same {
		return err
	}
	if direction == Loosen {
		change, err := insertChange(ctx, tx, key, old, new, by, "pending")
		result.Pending = append(result.Pending, change)
		return err
	}
	if err := upsertValue(ctx, tx, key, new); err != nil {
		return err
	}
	result.Applied[key] = new
	_, err = insertChange(ctx, tx, key, old, new, by, "applied")
	return err
}

func insertChange(ctx context.Context, tx pgx.Tx, key, old, new, by, status string) (Change, error) {
	c := Change{Key: key, Old: &old, New: new, By: by, Status: status}
	err := tx.QueryRow(ctx, `INSERT INTO exec.limit_changes (key, old, new, by, status)
		VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`, key, old, new, by, status).Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return Change{}, fmt.Errorf("policy: record change: %w", err)
	}
	return c, nil
}

func upsertValue(ctx context.Context, q DBTX, key, value string) error {
	_, err := q.Exec(ctx, `INSERT INTO exec.limits (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	if err != nil {
		return fmt.Errorf("policy: save %s: %w", key, err)
	}
	return nil
}

func publishLimits(ctx context.Context, tx pgx.Tx, result Proposal, by string) error {
	if len(result.Applied) == 0 && len(result.Pending) == 0 {
		return nil
	}
	_, err := events.Publish(ctx, tx, events.Draft{Source: SOURCE, Type: events.LimitsChanged,
		Payload: map[string]any{"applied": result.Applied, "pending": result.Pending, "by": by}})
	return err
}

func Pending(ctx context.Context, q DBTX) ([]Change, error) {
	rows, err := q.Query(ctx, `SELECT id, key, old, new, by, status, created_at FROM exec.limit_changes
		WHERE status = 'pending' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("policy: pending: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Change])
}

// A request made against a value that has since changed is rejected, never applied over the newer value.
func Confirm(ctx context.Context, db TxStarter, id int64, by string) (Change, error) {
	var change Change
	var stale bool
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		change, err = confirmTx(ctx, tx, id, by)
		stale = change.Status == "rejected"
		return err
	})
	if err == nil && stale {
		err = ErrLimitChanged
	}
	return change, err
}

func confirmTx(ctx context.Context, tx pgx.Tx, id int64, by string) (Change, error) {
	var change Change
	current, err := lockedLoad(ctx, tx)
	if err != nil {
		return change, err
	}
	if err := claimPending(ctx, tx, id, current, &change); err != nil || change.Status == "rejected" {
		return change, err
	}
	if err := upsertValue(ctx, tx, change.Key, change.New); err != nil {
		return change, err
	}
	return change, publishLimits(ctx, tx, Proposal{Applied: Values{change.Key: change.New}}, by)
}

func claimPending(ctx context.Context, tx pgx.Tx, id int64, current Values, change *Change) error {
	err := tx.QueryRow(ctx, `UPDATE exec.limit_changes
		SET status = CASE WHEN old IS NOT DISTINCT FROM ($2::jsonb ->> key) THEN 'applied' ELSE 'rejected' END
		WHERE id = $1 AND status = 'pending' RETURNING id, key, old, new, by, status, created_at`, id, current).
		Scan(&change.ID, &change.Key, &change.Old, &change.New, &change.By, &change.Status, &change.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotPending
	}
	if err != nil {
		return fmt.Errorf("policy: confirm: %w", err)
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
