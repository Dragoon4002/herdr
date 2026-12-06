package orchestrator

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

var replayAt = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func newReplayPipeline(verdict string) (*pipelineHarness, *[]svc.ForecastRequest) {
	seen := &[]svc.ForecastRequest{}
	h := newPipeline(verdict, fakeForecast{pUp: 0.3, seen: seen})
	h.p.Fund = fakeFund{fund: testFund()}
	h.market.news = []svc.NewsItem{
		{ID: "old", TS: replayAt.Add(-time.Hour), Title: "before"},
		{ID: "future", TS: replayAt.Add(time.Hour), Title: "after"},
	}
	return h, seen
}

func TestReplayNeverLeaksDataAfterAsOf(t *testing.T) {
	h, seen := newReplayPipeline("Buy")
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", AsOf: replayAt}); err != nil {
		t.Fatal(err)
	}
	if !h.market.lastTo.Equal(replayAt) {
		t.Fatalf("history asked up to %v", h.market.lastTo)
	}
	var snap Snapshot
	if err := json.Unmarshal([]byte(h.committee.inputs[0].Snapshot), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Candles) == 0 || len((*seen)[0].Candles) == 0 || !(*seen)[0].Fresh {
		t.Fatalf("snapshot candles %d forecast %+v", len(snap.Candles), *seen)
	}
	for _, c := range append(snap.Candles, (*seen)[0].Candles...) {
		if c.TS.Add(time.Hour).After(replayAt) {
			t.Fatalf("candle %v closes after as_of", c.TS)
		}
	}
	if len(snap.News) != 1 || snap.News[0].ID != "old" || snap.Price != nil {
		t.Fatalf("replay snapshot news %+v price %s", snap.News, snap.Price)
	}
}

func TestReplayIsLabeledAndDoesNotActByDefault(t *testing.T) {
	h, _ := newReplayPipeline("Buy")
	out, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", AsOf: replayAt})
	if err != nil {
		t.Fatal(err)
	}
	if out.Skipped || out.Action != nil || len(h.exec.proposed) != 0 || !out.Replay {
		t.Fatalf("replay outcome %+v", out)
	}
	d := h.decisions.saved[0]
	if !strings.Contains(string(d.Trigger), `"mode":"replay"`) || d.Reports.(map[string]any)["replay"] == nil {
		t.Fatalf("decision not labeled: %s %+v", d.Trigger, d.Reports)
	}
	last := h.progress.payloads[len(h.progress.payloads)-1]
	if last["replay"] != true || last["as_of"] != replayAt.Format(time.RFC3339) {
		t.Fatalf("verdict payload %+v", last)
	}
}

func TestParseAsOf(t *testing.T) {
	if got, err := parseAsOf("2026-11-21T06:00:00Z"); err != nil || !got.Equal(time.Date(2026, 11, 21, 6, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{"yesterday", time.Now().Add(time.Hour).Format(time.RFC3339)} {
		if _, err := parseAsOf(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestReplayActTradesAtCurrentPrice(t *testing.T) {
	h, _ := newReplayPipeline("Sell")
	h.committee.size = "1000"
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", AsOf: replayAt, Act: true}); err != nil {
		t.Fatal(err)
	}
	a := h.exec.proposed[0]
	if a.AssetIn != "hBTC" || a.Amount != units(1000/0.093, HTOKEN_DECIMALS) {
		t.Fatalf("replay sell must price at the live 0.093: %+v", a)
	}
	report := h.decisions.saved[0].Reports.(map[string]any)["replay"].(map[string]any)
	if report["priced_at"] != "current" || report["price_now"] != 0.093 {
		t.Fatalf("replay report %+v", report)
	}
}
