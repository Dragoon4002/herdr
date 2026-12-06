package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

func setupDB(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return NewStore(pool), pool
}

func TestReservedDecisionIsRunningUntilFinished(t *testing.T) {
	s, pool := setupDB(t)
	ctx := t.Context()
	id, err := s.SaveDecision(ctx, Decision{Trigger: json.RawMessage(`{}`), Source: "user", Asset: "HBAR", InputsHash: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if d, err := s.Decision(ctx, id); err != nil || d.Verdict != nil {
		t.Fatalf("reserved %+v %v", d, err)
	}
	finished := Decision{ID: id, Verdict: "Hold", Reports: map[string]any{"trader": "wait"}, Debate: []map[string]any{{"side": "bull"}}}
	if got, err := s.SaveDecision(ctx, finished); err != nil || got != id {
		t.Fatalf("finish %d %v", got, err)
	}
	d, err := s.Decision(ctx, id)
	if err != nil || *d.Verdict != "Hold" || d.Source != "user" || !strings.Contains(string(d.Reports), "wait") {
		t.Fatalf("finished %+v %v", d, err)
	}
	s.Notify(ctx, events.CommitteeProgress, map[string]any{"decision_id": id})
	var depth int
	if err := pool.QueryRow(ctx, `SELECT depth FROM shared.events WHERE type = $1`, events.CommitteeProgress).Scan(&depth); err != nil || depth < 1 {
		t.Fatalf("progress depth %d %v", depth, err)
	}
}

func TestDecisionRoundTrip(t *testing.T) {

	s, _ := setupDB(t)
	ctx := t.Context()
	id, err := s.SaveDecision(ctx, Decision{
		Trigger: json.RawMessage(`{"event_id":1}`), Source: "committee", Asset: "HBAR", InputsHash: "h", Verdict: "Buy",
		Reports: map[string]any{"legends": []map[string]any{{"legend": "druckenmiller"}}}, Debate: []map[string]any{{"side": "bull"}},
		Action: &svc.Action{Type: "swap", AssetIn: "USDC", AssetOut: "HBAR", Amount: "1", Decimals: 6},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetRiskResult(ctx, id, json.RawMessage(`{"result":"executed","mode":"paper"}`)); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListDecisions(ctx, "HBAR", 0)
	if err != nil || len(list) != 1 || *list[0].Verdict != "Buy" || *list[0].Mode != "paper" {
		t.Fatalf("list %+v err %v", list, err)
	}
	d, err := s.Decision(ctx, id)
	if err != nil || string(d.Legends) == "[]" || d.Asset != "HBAR" {
		t.Fatalf("detail %+v err %v", d, err)
	}
	if _, err := s.Decision(ctx, id+1); err != ErrNotFound {
		t.Fatalf("missing err %v", err)
	}
}
