package events

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const NOTIFY_CHANNEL = "events"

type Event struct {
	ID       int64
	TS       time.Time
	Source   string
	Type     string
	Severity string
	Payload  json.RawMessage
	CauseID  *int64
	Depth    int
}

type Draft struct {
	Source   string
	Type     string
	Severity string
	Payload  any
	causeID  *int64
	depth    int
}

func (d Draft) CausedBy(parent Event) Draft {
	d.causeID = &parent.ID
	d.depth = parent.Depth + 1
	return d
}

// For AI-caused events with no stored parent: depth > 0 keeps them from waking the committee.
func (d Draft) WithDepth(depth int) Draft {
	d.depth = depth
	return d
}

// NOTIFY inside the tx is only delivered on commit, so listeners never see rolled-back events.
func Publish(ctx context.Context, tx pgx.Tx, d Draft) (int64, error) {
	payload, err := json.Marshal(orEmpty(d.Payload))
	if err != nil {
		return 0, fmt.Errorf("events: payload: %w", err)
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO shared.events (source, type, severity, payload, cause_id, depth)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		d.Source, d.Type, severityOrInfo(d.Severity), payload, d.causeID, d.depth).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("events: insert: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, NOTIFY_CHANNEL, strconv.FormatInt(id, 10)); err != nil {
		return 0, fmt.Errorf("events: notify: %w", err)
	}
	return id, nil
}

func orEmpty(payload any) any {
	if payload == nil {
		return map[string]any{}
	}
	return payload
}

func severityOrInfo(severity string) string {
	if severity == "" {
		return Info
	}
	return severity
}
