package orchestrator

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

type InboxItem struct {
	EventID  int64           `json:"event_id"`
	TS       time.Time       `json:"ts"`
	Source   string          `json:"source"`
	Type     string          `json:"type"`
	Severity string          `json:"severity"`
	Payload  json.RawMessage `json:"payload"`
	Depth    int             `json:"depth"`
}

func (s *Store) AddInbox(ctx context.Context, eventID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO agent.inbox (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, eventID)
	return err
}

func (s *Store) Inbox(ctx context.Context) ([]InboxItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.id, e.ts, e.source, e.type, e.severity, e.payload, e.depth
		FROM agent.inbox i JOIN shared.events e ON e.id = i.event_id WHERE i.acked_at IS NULL ORDER BY e.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[InboxItem])
}

func (s *Store) AckInbox(ctx context.Context, eventID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent.inbox SET acked_at = now() WHERE event_id = $1 AND acked_at IS NULL`, eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
