package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const (
	EVENT_SOURCE       = "orchestrator"
	DEFAULT_LIST_LIMIT = 50
	MAX_LIST_LIMIT     = 500
)

var (
	ErrNotFound      = errors.New("orchestrator: not found")
	ErrNotExecutable = errors.New("orchestrator: decision has no pending action")
)

// Decision with an ID fills in a row reserved when the committee started.
type Decision struct {
	ID         int64
	Trigger    json.RawMessage
	Source     string
	Asset      string
	InputsHash string
	Reports    any
	Debate     any
	Verdict    string
	Action     *svc.Action
}

type DecisionSummary struct {
	ID        int64     `json:"id"`
	Asset     string    `json:"asset"`
	Verdict   *string   `json:"verdict"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"created_at"`
	Mode      *string   `json:"mode"`
}

type DecisionDetail struct {
	ID         int64           `json:"id"`
	Trigger    json.RawMessage `json:"trigger"`
	Source     string          `json:"source"`
	Asset      string          `json:"asset"`
	InputsHash string          `json:"inputs_hash"`
	Reports    json.RawMessage `json:"reports"`
	Debate     json.RawMessage `json:"debate"`
	Legends    json.RawMessage `json:"legends"`
	Verdict    *string         `json:"verdict"`
	Action     json.RawMessage `json:"action"`
	RiskResult json.RawMessage `json:"risk_result"`
	CreatedAt  time.Time       `json:"created_at"`
	HCS        json.RawMessage `json:"hcs"`
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) SaveDecision(ctx context.Context, d Decision) (int64, error) {
	if d.ID != 0 {
		return d.ID, s.finishDecision(ctx, d)
	}
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO agent.decisions (trigger, source, asset, inputs_hash, reports, debate, verdict, action)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		d.Trigger, d.Source, d.Asset, d.InputsHash, d.Reports, d.Debate, nullString(d.Verdict), d.Action).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("orchestrator: save decision: %w", err)
	}
	return id, nil
}

func (s *Store) finishDecision(ctx context.Context, d Decision) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent.decisions SET reports = $2, debate = $3, verdict = $4, action = $5 WHERE id = $1`,
		d.ID, d.Reports, d.Debate, nullString(d.Verdict), d.Action)
	if err != nil {
		return fmt.Errorf("orchestrator: finish decision: %w", err)
	}
	return nil
}

func (s *Store) SetRiskResult(ctx context.Context, id int64, risk json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent.decisions SET risk_result = $2 WHERE id = $1`, id, risk)
	return err
}

func (s *Store) ListDecisions(ctx context.Context, asset string, limit int) ([]DecisionSummary, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, asset, verdict, source, created_at, risk_result->>'mode'
		FROM agent.decisions WHERE ($1 = '' OR asset = $1) ORDER BY id DESC LIMIT $2`, asset, clampLimit(limit))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DecisionSummary])
}

func (s *Store) Decision(ctx context.Context, id int64) (DecisionDetail, error) {
	var d DecisionDetail
	err := s.pool.QueryRow(ctx, `SELECT id, trigger, source, asset, inputs_hash, coalesce(reports, 'null'), coalesce(debate, 'null'),
		coalesce(reports->'legends', '[]'), verdict, coalesce(action, 'null'), coalesce(risk_result, 'null'), created_at
		FROM agent.decisions WHERE id = $1`, id).Scan(&d.ID, &d.Trigger, &d.Source, &d.Asset, &d.InputsHash, &d.Reports,
		&d.Debate, &d.Legends, &d.Verdict, &d.Action, &d.RiskResult, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return DecisionDetail{}, ErrNotFound
	}
	d.HCS = json.RawMessage("null")
	return d, err
}

// ClaimExecution atomically marks a decision's action as taken so a double click cannot trade twice.
func (s *Store) ClaimExecution(ctx context.Context, id int64) (svc.Action, error) {
	var a svc.Action
	err := s.pool.QueryRow(ctx, `UPDATE agent.decisions SET risk_result = '{"result":"pending"}'
		WHERE id = $1 AND action IS NOT NULL
		AND (risk_result IS NULL OR risk_result ? 'error' OR risk_result->>'result' = 'denied') RETURNING action`, id).Scan(&a)
	if errors.Is(err, pgx.ErrNoRows) {
		return svc.Action{}, ErrNotExecutable
	}
	return a, err
}

func (s *Store) Event(ctx context.Context, id int64) (events.Event, error) {
	var e events.Event
	err := s.pool.QueryRow(ctx, `SELECT id, ts, source, type, severity, payload, cause_id, depth FROM shared.events WHERE id = $1`, id).
		Scan(&e.ID, &e.TS, &e.Source, &e.Type, &e.Severity, &e.Payload, &e.CauseID, &e.Depth)
	if errors.Is(err, pgx.ErrNoRows) {
		return events.Event{}, ErrNotFound
	}
	return e, err
}

func (s *Store) Publish(ctx context.Context, eventType string, payload map[string]any) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: EVENT_SOURCE, Type: eventType, Severity: events.Warn, Payload: payload})
		return err
	})
	if err != nil {
		slog.Warn("orchestrator: publish", "type", eventType, "err", err)
	}
}

// Notify publishes a notify-only event: depth 1 means it can never wake the committee.
func (s *Store) Notify(ctx context.Context, eventType string, payload map[string]any) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: EVENT_SOURCE, Type: eventType, Severity: events.Info, Payload: payload}.WithDepth(1))
		return err
	})
	if err != nil {
		slog.Warn("orchestrator: notify", "type", eventType, "err", err)
	}
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return DEFAULT_LIST_LIMIT
	}
	return min(limit, MAX_LIST_LIMIT)
}

func nullString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
