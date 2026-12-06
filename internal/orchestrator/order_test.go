package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/adk/session"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

func TestManualBuySavesExecutableDecisionWithoutCommittee(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{pUp: 0.1})
	out, err := h.p.Order(t.Context(), ManualOrder{Asset: "ETH", Side: "buy", USD: 100, Reason: "ETF flows"})
	if err != nil {
		t.Fatal(err)
	}
	if h.committee.runs != 0 || len(h.exec.proposed) != 0 {
		t.Fatalf("committee runs %d proposals %d", h.committee.runs, len(h.exec.proposed))
	}
	d := h.decisions.saved[0]
	a := d.Action
	if out.DecisionID != 1 || d.Verdict != "Buy" || d.Source != SOURCE_USER || d.Asset != "hETH" || a == nil {
		t.Fatalf("decision %+v", d)
	}
	if a.AssetIn != FUND_CASH || a.AssetOut != "hETH" || a.Amount != "100000000" || a.Decimals != FUND_CASH_DECIMALS || a.Source != SOURCE_USER || a.Venue != FUND_VENUE {
		t.Fatalf("action %+v", a)
	}
	if a.Stop == "" || parseFloat(a.Stop) >= h.market.lastClose() {
		t.Fatalf("buy needs a stop below entry for the gate: %q", a.Stop)
	}
	var trigger map[string]any
	_ = json.Unmarshal(d.Trigger, &trigger)
	if trigger["type"] != TRIGGER_MANUAL_ORDER || out.Verdict.Rationale != "Manager order: ETF flows" || out.Mode != "paper" {
		t.Fatalf("trigger %v rationale %q mode %q", trigger, out.Verdict.Rationale, out.Mode)
	}
}

func TestManualSellSizesInAssetUnitsAtLastClose(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{})
	if _, err := h.p.Order(t.Context(), ManualOrder{Asset: "hBTC", Side: "SELL", USD: 50}); err != nil {
		t.Fatal(err)
	}
	a := h.decisions.saved[0].Action
	if a.AssetIn != "hBTC" || a.AssetOut != FUND_CASH || a.Decimals != HTOKEN_DECIMALS || a.Amount != units(50/h.market.lastClose(), HTOKEN_DECIMALS) {
		t.Fatalf("action %+v", a)
	}
}

func TestManualOrderRejectsBadInput(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{})
	for _, o := range []ManualOrder{
		{Asset: "DOGE", Side: "buy", USD: 10},
		{Asset: "hETH", Side: "hold", USD: 10},
		{Asset: "hETH", Side: "buy", USD: 0},
	} {
		if _, err := h.p.Order(t.Context(), o); err == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
	if len(h.decisions.saved) != 0 {
		t.Fatalf("saved %+v", h.decisions.saved)
	}
}

func TestChatTradePrepareEmitsManualCardWithoutCommittee(t *testing.T) {
	m := llmtest.New("", llmtest.ToolCall("o", TOOL_ORDER, map[string]any{"asset": "hETH", "side": "buy", "usd": 100}), llmtest.Text("card above"))
	h := newPipeline("Hold", fakeForecast{})
	runner := &fakeRunner{}
	c := &Chat{Model: func(context.Context) (model.LLM, error) { return m, nil }, Pipeline: runner, Order: h.p.Order, Sessions: session.InMemoryService(), Limits: DEFAULT_TURN_LIMITS}
	got := turn(t, c, "buy $100 of hETH")
	if runner.count() != 0 || len(h.exec.proposed) != 0 {
		t.Fatalf("committee %d proposals %d", runner.count(), len(h.exec.proposed))
	}
	for _, e := range got {
		if e.Type == EventVerdict {
			card := e.Data.(map[string]any)
			if card["manual"] != true || card["verdict"] != "Buy" || fmt.Sprint(card["decision_id"]) != "1" {
				t.Fatalf("card %v", card)
			}
			return
		}
	}
	t.Fatalf("no verdict card in %v", types(got))
}

func TestChatStreamPingsWhileToolsRun(t *testing.T) {
	rec := httptest.NewRecorder()
	s := &sseWriter{w: rec}
	stop := s.keepAlive(5 * time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if rec.Body.Len() != 0 {
		stop()
		t.Fatalf("pinged before the stream started, so a pre-stream error could not be JSON: %q", rec.Body.String())
	}
	s.send(ChatEvent{Type: EventToolCall, Data: map[string]any{"name": TOOL_COMMITTEE}})
	time.Sleep(30 * time.Millisecond)
	stop()
	if !strings.Contains(rec.Body.String(), ": ping\n\n") {
		t.Fatalf("no keep-alive in %q", rec.Body.String())
	}
}

func TestManualOrderNotesPerTradeCapWithoutBlocking(t *testing.T) {
	h := newPipeline("Hold", fakeForecast{})
	big, err := h.p.Order(t.Context(), ManualOrder{Asset: "hETH", Side: "buy", USD: 100})
	if err != nil || big.Action == nil || !strings.Contains(big.Note, "$20 per-trade cap") {
		t.Fatalf("err %v note %q", err, big.Note)
	}
	small, _ := h.p.Order(t.Context(), ManualOrder{Asset: "hETH", Side: "buy", USD: 20})
	if small.Note != "" {
		t.Fatalf("note on an in-cap order: %q", small.Note)
	}
	if card := orderReply(big)["card"].(map[string]any); card["note"] != big.Note {
		t.Fatalf("card %v", card)
	}
}
