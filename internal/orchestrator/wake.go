package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
)

const (
	WAKE_CONSUMER     = "orchestrator.wake"
	HOLD_BACKOFF_BASE = 15 * time.Minute
	HOLD_BACKOFF_MAX  = 24 * time.Hour
	MAX_BACKOFF_SHIFT = 16
)

var WAKE_TYPES = []string{
	events.MonitorFired, events.StrategySignal, events.ScheduleTick,
	events.RiskBreach, events.ApprovalPending, events.ApprovalTimeout,
}

type Runner interface {
	Run(ctx context.Context, req Request) (Outcome, error)
}

type Inbox interface {
	AddInbox(ctx context.Context, eventID int64) error
}

type Waker struct {
	pipeline Runner
	inbox    Inbox
	llmReady func(context.Context) bool
	backoff  holdBackoff
	now      func() time.Time
}

func NewWaker(pipeline Runner, inbox Inbox, llmReady func(context.Context) bool) *Waker {
	return &Waker{pipeline: pipeline, inbox: inbox, llmReady: llmReady, now: time.Now}
}

func (w *Waker) Consume(ctx context.Context, pool *pgxpool.Pool) error {
	return events.Consume(ctx, pool, WAKE_CONSUMER, WAKE_TYPES, w.Handle)
}

var ErrNotWakeable = errors.New("orchestrator: event cannot wake the committee")

// Wakeable admits only depth-0 allowlisted events for an asset; AI-caused events are notify-only.
func Wakeable(e events.Event) (wakePayload, error) {
	p := parsePayload(e.Payload)
	if !slices.Contains(WAKE_TYPES, e.Type) || e.Depth > 0 || p.Asset == "" || p.alreadyExecuted() {
		return p, ErrNotWakeable
	}
	return p, nil
}

func wakeRequest(e events.Event, p wakePayload, skipFilter bool) Request {
	return Request{Asset: p.Asset, Kind: p.Kind, Source: p.source(), Trigger: wakeTrigger(e), Act: true, CauseEventID: e.ID, SkipFilter: skipFilter}
}

// Trigger is a manual wake: it bypasses the hold backoff, never the depth rule.
func (w *Waker) Trigger(ctx context.Context, e events.Event, skipFilter bool) (Outcome, error) {
	p, err := Wakeable(e)
	if err != nil {
		return Outcome{}, err
	}
	return w.pipeline.Run(ctx, wakeRequest(e, p, skipFilter))
}

func (w *Waker) Handle(ctx context.Context, e events.Event) error {
	if !slices.Contains(WAKE_TYPES, e.Type) {
		return nil
	}
	payload, err := Wakeable(e)
	if err != nil || !w.llmReady(ctx) {
		return w.inbox.AddInbox(ctx, e.ID)
	}
	now := w.now()
	if !w.backoff.allow(payload.Asset, now) {
		slog.Info("wake: asset backing off after holds", "asset", payload.Asset, "event", e.ID)
		return w.inbox.AddInbox(ctx, e.ID)
	}
	out, err := w.pipeline.Run(ctx, wakeRequest(e, payload, false))
	if err != nil {
		// A failed run must not wedge the cursor; the human sees it in the inbox instead.
		slog.Warn("wake: pipeline failed", "event", e.ID, "err", err)
		return w.inbox.AddInbox(ctx, e.ID)
	}
	w.backoff.record(payload.Asset, out.Verdict.Verdict, now)
	return nil
}

type wakePayload struct {
	Asset      string `json:"asset"`
	Kind       string `json:"kind"`
	MonitorID  *int64 `json:"monitor_id"`
	StrategyID *int64 `json:"strategy_id"`
	// Rule strategies with require_committee=false already proposed to the executor themselves.
	RequireCommittee *bool `json:"require_committee"`
}

func (p wakePayload) alreadyExecuted() bool {
	return p.RequireCommittee != nil && !*p.RequireCommittee
}

func parsePayload(raw json.RawMessage) wakePayload {
	var p wakePayload
	_ = json.Unmarshal(raw, &p)
	return p
}

func (p wakePayload) source() string {
	switch {
	case p.MonitorID != nil:
		return fmt.Sprintf("rule:monitor:%d", *p.MonitorID)
	case p.StrategyID != nil:
		return fmt.Sprintf("rule:strategy:%d", *p.StrategyID)
	}
	return SOURCE_COMMITTEE
}

func wakeTrigger(e events.Event) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"event_id": e.ID, "type": e.Type, "payload": e.Payload})
	return raw
}

type holdBackoff struct {
	mu    sync.Mutex
	state map[string]holdState
}

type holdState struct {
	holds int
	until time.Time
}

func (b *holdBackoff) allow(asset string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !now.Before(b.state[asset].until)
}

// record doubles the quiet period after each consecutive Hold/skip; any other verdict resets it.
func (b *holdBackoff) record(asset, verdict string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == nil {
		b.state = map[string]holdState{}
	}
	if verdict != "Hold" && verdict != VERDICT_SKIPPED {
		delete(b.state, asset)
		return
	}
	s := b.state[asset]
	s.holds++
	wait := HOLD_BACKOFF_MAX
	if shift := s.holds - 1; shift < MAX_BACKOFF_SHIFT {
		wait = min(HOLD_BACKOFF_BASE<<shift, HOLD_BACKOFF_MAX)
	}
	s.until = now.Add(wait)
	b.state[asset] = s
}
