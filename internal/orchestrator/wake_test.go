package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"time"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
)

type fakeRunner struct {
	mu      sync.Mutex
	verdict string
	tokens  int64
	reqs    []Request
}

func (r *fakeRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.reqs)
}

func (r *fakeRunner) last() Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reqs[len(r.reqs)-1]
}

func (r *fakeRunner) Run(_ context.Context, req Request) (Outcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, req)

	out := Outcome{Asset: req.Asset, Committee: &committee.Result{Tokens: r.tokens}}
	out.Verdict.Verdict = r.verdict
	return out, nil
}

type fakeInbox struct{ ids []int64 }

func (f *fakeInbox) AddInbox(_ context.Context, id int64) error {
	f.ids = append(f.ids, id)
	return nil
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newWaker(verdict string) (*Waker, *fakeRunner, *fakeInbox, *clock) {
	r, inbox, c := &fakeRunner{verdict: verdict}, &fakeInbox{}, &clock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	w := NewWaker(r, inbox, func(context.Context) bool { return true })
	w.now = c.Now
	return w, r, inbox, c
}

func event(id int64, eventType string, depth int) events.Event {
	return events.Event{ID: id, Type: eventType, Depth: depth, Payload: json.RawMessage(`{"asset":"HBAR","monitor_id":7}`)}
}

func TestFillCausedEventNeverWakesCommittee(t *testing.T) {
	w, r, inbox, _ := newWaker("Buy")
	if err := w.Handle(t.Context(), event(1, events.OrderFilled, 1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Handle(t.Context(), event(2, events.MonitorFired, 1)); err != nil {
		t.Fatal(err)
	}
	if len(r.reqs) != 0 {
		t.Fatalf("committee woke: %+v", r.reqs)
	}
	if len(inbox.ids) != 1 || inbox.ids[0] != 2 {
		t.Fatalf("depth>0 wake event should be notify-only, inbox %v", inbox.ids)
	}
}

func TestRuleExecutedSignalIsNotifyOnly(t *testing.T) {
	w, r, inbox, _ := newWaker("Buy")
	e := events.Event{ID: 5, Type: events.StrategySignal, Payload: json.RawMessage(`{"asset":"HBAR","strategy_id":2,"require_committee":false}`)}
	if err := w.Handle(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	if len(r.reqs) != 0 || len(inbox.ids) != 1 {
		t.Fatalf("reqs %+v inbox %v", r.reqs, inbox.ids)
	}
	e.Payload = json.RawMessage(`{"asset":"HBAR","strategy_id":2,"require_committee":true}`)
	if err := w.Handle(t.Context(), e); err != nil || len(r.reqs) != 1 {
		t.Fatalf("committee-gated signal should run, reqs %d err %v", len(r.reqs), err)
	}
}

func TestDepthZeroWakeRunsPipelineAndActs(t *testing.T) {
	w, r, _, _ := newWaker("Buy")
	if err := w.Handle(t.Context(), event(3, events.MonitorFired, 0)); err != nil {
		t.Fatal(err)
	}
	if len(r.reqs) != 1 || !r.reqs[0].Act || r.reqs[0].Source != "rule:monitor:7" || r.reqs[0].Asset != "HBAR" {
		t.Fatalf("reqs %+v", r.reqs)
	}
}

func TestRepeatedHoldBacksOff(t *testing.T) {
	w, r, _, c := newWaker("Hold")
	wake := func(after time.Duration) {
		c.now = c.now.Add(after)
		if err := w.Handle(t.Context(), event(1, events.StrategySignal, 0)); err != nil {
			t.Fatal(err)
		}
	}
	wake(0)
	wake(time.Minute)
	if len(r.reqs) != 1 {
		t.Fatalf("first hold should back off, runs %d", len(r.reqs))
	}
	wake(HOLD_BACKOFF_BASE)
	if len(r.reqs) != 2 {
		t.Fatalf("backoff should expire, runs %d", len(r.reqs))
	}
	wake(HOLD_BACKOFF_BASE + time.Minute)
	if len(r.reqs) != 2 {
		t.Fatalf("second hold should double the wait, runs %d", len(r.reqs))
	}
	wake(HOLD_BACKOFF_BASE)
	if len(r.reqs) != 3 {
		t.Fatalf("doubled backoff should expire, runs %d", len(r.reqs))
	}
}

func TestBackedOffEventLandsInInbox(t *testing.T) {
	w, _, inbox, c := newWaker("Hold")
	_ = w.Handle(t.Context(), event(1, events.StrategySignal, 0))
	c.now = c.now.Add(time.Minute)
	_ = w.Handle(t.Context(), event(2, events.StrategySignal, 0))
	if len(inbox.ids) != 1 || inbox.ids[0] != 2 {
		t.Fatalf("backed-off event dropped, inbox %v", inbox.ids)
	}
}

func TestHoldBackoffNeverOverflows(t *testing.T) {
	var b holdBackoff
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	for range 200 {
		b.record("HBAR", "Hold", now)
	}
	wait := b.state["HBAR"].until.Sub(now)
	if wait != HOLD_BACKOFF_MAX {
		t.Fatalf("wait %s want %s", wait, HOLD_BACKOFF_MAX)
	}
}

func TestManualTriggerSkipsFilterAndBackoff(t *testing.T) {
	w, r, inbox, _ := newWaker("Hold")
	_ = w.Handle(t.Context(), event(1, events.MonitorFired, 0))
	if _, err := w.Trigger(t.Context(), event(1, events.MonitorFired, 0), true); err != nil {
		t.Fatal(err)
	}
	if len(r.reqs) != 2 || !r.reqs[1].SkipFilter || !r.reqs[1].Act || r.reqs[1].CauseEventID != 1 || len(inbox.ids) != 0 {
		t.Fatalf("reqs %+v inbox %v", r.reqs, inbox.ids)
	}
	if _, err := w.Trigger(t.Context(), event(2, events.OrderFilled, 1), true); !errors.Is(err, ErrNotWakeable) {
		t.Fatalf("fill-caused event must never wake the committee, err %v", err)
	}
}

func TestWakeCarriesCauseEventID(t *testing.T) {
	w, r, _, _ := newWaker("Buy")
	_ = w.Handle(t.Context(), event(42, events.MonitorFired, 0))
	if r.reqs[0].CauseEventID != 42 {
		t.Fatalf("cause %d", r.reqs[0].CauseEventID)
	}
}

func TestNonHoldResetsBackoff(t *testing.T) {
	w, r, _, c := newWaker("Buy")
	for range 3 {
		if err := w.Handle(t.Context(), event(1, events.StrategySignal, 0)); err != nil {
			t.Fatal(err)
		}
		c.now = c.now.Add(time.Second)
	}
	if len(r.reqs) != 3 {
		t.Fatalf("runs %d", len(r.reqs))
	}
}

func TestLLMLessModeRoutesToInbox(t *testing.T) {
	r, inbox := &fakeRunner{}, &fakeInbox{}
	w := NewWaker(r, inbox, func(context.Context) bool { return false })
	if err := w.Handle(t.Context(), event(4, events.RiskBreach, 0)); err != nil {
		t.Fatal(err)
	}
	if len(r.reqs) != 0 || len(inbox.ids) != 1 {
		t.Fatalf("reqs %v inbox %v", r.reqs, inbox.ids)
	}
}

func TestRunGateOnePerAssetTwoTotal(t *testing.T) {
	var g runGate
	doneHBAR, err := g.start("HBAR")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.start("HBAR"); !errors.Is(err, ErrAssetRunning) {
		t.Fatalf("dup asset err %v", err)
	}
	if _, err := g.start("NVDA"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.start("ETH"); !errors.Is(err, ErrGateFull) {
		t.Fatalf("third run err %v", err)
	}
	doneHBAR()
	if _, err := g.start("ETH"); err != nil {
		t.Fatalf("slot not released: %v", err)
	}
}
