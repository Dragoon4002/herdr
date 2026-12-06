package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

const (
	HUMAN_SOURCE = "user"
	AI_DEPTH     = 1
)

var ErrUnknownCause = errors.New("policy: unknown cause_event_id")

// Lineage decides an event's depth: anything caused by an AI decision must not re-wake the committee.
type Lineage struct {
	Cause *events.Event
	AI    bool
}

func (l Lineage) Apply(d events.Draft) events.Draft {
	if l.Cause != nil {
		return d.CausedBy(*l.Cause)
	}
	if l.AI {
		return d.WithDepth(AI_DEPTH)
	}
	return d
}

func SourceLineage(source string) Lineage { return Lineage{AI: source != HUMAN_SOURCE} }

func LineageOf(ctx context.Context, q DBTX, a trade.Action) (Lineage, error) {
	lin := SourceLineage(a.Source)
	if a.CauseEventID == nil {
		return lin, nil
	}
	cause := events.Event{ID: *a.CauseEventID}
	err := q.QueryRow(ctx, `SELECT depth FROM shared.events WHERE id = $1`, cause.ID).Scan(&cause.Depth)
	if errors.Is(err, pgx.ErrNoRows) {
		return Lineage{}, fmt.Errorf("%w: %w %d", trade.ErrInvalidAction, ErrUnknownCause, cause.ID)
	}
	if err != nil {
		return Lineage{}, fmt.Errorf("policy: load cause: %w", err)
	}
	lin.Cause = &cause
	return lin, nil
}
