package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

// Real replies add roughly 20k tokens (outputs plus reports quoted into later prompts) on top of these prompts.
const MAX_PROMPT_TOKENS = 15_000

func TestStockRunPromptsFitTokenBudget(t *testing.T) {
	h := newFundPipeline("Buy", "0")
	h.market.candles = longHistory(21 * 24)
	for i := range 20 {
		h.market.news = append(h.market.news, svc.NewsItem{ID: fmt.Sprint(i), TS: time.Now(), Title: strings.Repeat("headline ", 12), URL: "https://example.com/a"})
	}
	quick, deep := llmtest.New(""), llmtest.New("Buy")
	h.p.Committee = func(ctx context.Context, in committee.Input) (committee.Result, error) {
		return committee.Run(ctx, committee.Models{Quick: quick, Deep: deep}, committee.DEFAULT_DEBATE_ROUNDS, in)
	}
	if _, err := h.p.Run(t.Context(), Request{Asset: "hNVDA", Source: "user"}); err != nil {
		t.Fatal(err)
	}
	chars := 0
	for _, m := range []*llmtest.Model{quick, deep} {
		for _, req := range m.Requests() {
			for _, p := range req.Config.SystemInstruction.Parts {
				chars += len(p.Text)
			}
		}
	}
	calls := len(quick.Calls()) + len(deep.Calls())
	t.Logf("calls %d, prompt chars %d (~%d tokens)", calls, chars, chars/4)
	if chars/4 > MAX_PROMPT_TOKENS || calls > 14 {
		t.Fatalf("prompts ~%d tokens over %d calls", chars/4, calls)
	}
}

func longHistory(n int) []svc.Candle {
	start := time.Now().Add(-time.Duration(n+1) * time.Hour).Truncate(time.Hour)
	out := make([]svc.Candle, n)
	for i := range out {
		px := 130 + float64(i%37) - float64(i)/20
		out[i] = svc.Candle{TS: start.Add(time.Duration(i) * time.Hour), O: fmt.Sprintf("%.2f", px), H: fmt.Sprintf("%.2f", px+1.2),
			L: fmt.Sprintf("%.2f", px-1.1), C: fmt.Sprintf("%.2f", px+0.3), V: "12345.678"}
	}
	return out
}
