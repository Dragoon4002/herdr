package orchestrator

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

type fakeFund struct {
	fund svc.Fund
	err  error
}

func (f fakeFund) Fund(context.Context) (svc.Fund, error) { return f.fund, f.err }

func testFund() svc.Fund {
	return svc.Fund{NavUSD: 10000, MaxTradeBps: 2000, AllowedAssets: []string{"hUSDC", "hBTC", "hNVDA"},
		Holdings: []svc.Holding{{Symbol: "hUSDC", Amount: "8000", ValueUSD: 8000}, {Symbol: "hBTC", Amount: "0.02", ValueUSD: 2000}, {Symbol: "hNVDA", Amount: "0", ValueUSD: 0}}}
}

func TestFundSizeDefaultsToFivePercentOfNAV(t *testing.T) {
	got := fundState{fund: testFund(), ok: true}.size("hBTC", "Buy", 0)
	if got != 500 {
		t.Fatalf("size %v", got)
	}
}

func TestFundSizeCapsAtMaxTradeAndCash(t *testing.T) {
	f := fundState{fund: testFund(), ok: true}
	if got := f.size("hBTC", "Buy", 5000); got != 2000 {
		t.Fatalf("capped buy %v", got)
	}
	f.fund.Holdings[0].ValueUSD = 300
	if got := f.size("hBTC", "Buy", 1000); got != 300 {
		t.Fatalf("cash-capped buy %v", got)
	}
}

func TestFundSizeSellCappedByHoldingAndAllowedAssets(t *testing.T) {
	f := fundState{fund: testFund(), ok: true}
	if got := f.size("hBTC", "Sell", 1500); got != 1500 {
		t.Fatalf("sell %v", got)
	}
	if got := f.size("hNVDA", "Sell", 500); got != 0 {
		t.Fatalf("sell without holding %v", got)
	}
	if got := f.size("hTSLA", "Buy", 500); got != 0 {
		t.Fatalf("asset outside mandate %v", got)
	}
}

func TestFundSizeFallsBackToPMSizeWithoutFund(t *testing.T) {
	if got := (fundState{}).size("hBTC", "Buy", 20); got != 20 {
		t.Fatalf("fallback %v", got)
	}
}

func TestFundContextShowsMandateAndHoldings(t *testing.T) {
	text := fundContext(testFund(), "hBTC")
	for _, want := range []string{"investors' money", "$10,000.00", "hUSDC $8,000.00 (80.0%)", "hBTC 0.02 = $2,000.00 (20.0%)", "20% of NAV ($2,000.00)", "5% of NAV ($500.00)", "Cash: 80.0%", "hBTC weight now: 20.0%"} {
		if !strings.Contains(text, want) {
			t.Errorf("fund context missing %q:\n%s", want, text)
		}
	}
}

func newFundPipeline(verdict, size string) *pipelineHarness {
	h := newPipeline(verdict, fakeForecast{pUp: 0.8})
	h.committee.size = size
	h.p.Fund = fakeFund{fund: testFund()}
	return h
}

func TestHTokenBuyIsUSDCToAssetSizedFromNAV(t *testing.T) {
	h := newFundPipeline("Buy", "0")
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", Act: true}); err != nil {
		t.Fatal(err)
	}
	a := h.exec.proposed[0]
	if a.AssetIn != "hUSDC" || a.AssetOut != "hBTC" || a.Decimals != 6 || a.Amount != "500000000" || a.Venue != FUND_VENUE || a.Type != "swap" {
		t.Fatalf("buy action %+v", a)
	}
	if !strings.Contains(h.committee.inputs[0].Portfolio, "hBTC 0.02") || h.committee.inputs[0].Kind != KindCrypto {
		t.Fatalf("committee input %+v", h.committee.inputs[0])
	}
}

func TestHTokenSellIsAssetToUSDCIn18Decimals(t *testing.T) {
	h := newFundPipeline("Sell", "1000")
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", Act: true}); err != nil {
		t.Fatal(err)
	}
	a := h.exec.proposed[0]
	want := units(1000/h.market.lastClose(), HTOKEN_DECIMALS)
	if a.AssetIn != "hBTC" || a.AssetOut != "hUSDC" || a.Decimals != 18 || a.Amount != want || len(a.Amount) < 18 {
		t.Fatalf("sell action %+v want amount %s", a, want)
	}
}

func TestStockHTokenRunsAsStock(t *testing.T) {
	h := newFundPipeline("Hold", "0")
	if _, err := h.p.Run(t.Context(), Request{Asset: "hNVDA", Source: "user"}); err != nil {
		t.Fatal(err)
	}
	if h.committee.inputs[0].Kind != KindStock {
		t.Fatalf("kind %s", h.committee.inputs[0].Kind)
	}
}

func TestFundUnavailableFallsBackToPMSize(t *testing.T) {
	h := newFundPipeline("Buy", "20")
	h.p.Fund = fakeFund{err: errors.New("404")}
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user", Act: true}); err != nil {
		t.Fatal(err)
	}
	if a := h.exec.proposed[0]; a.Amount != "20000000" || a.AssetIn != "hUSDC" {
		t.Fatalf("fallback action %+v", a)
	}
}

func TestVerdictEventCarriesInvestorSummary(t *testing.T) {
	h := newFundPipeline("Buy", "0")
	if _, err := h.p.Run(t.Context(), Request{Asset: "hBTC", Source: "user"}); err != nil {
		t.Fatal(err)
	}
	last := h.progress.payloads[len(h.progress.payloads)-1]
	if last["stage"] != STAGE_VERDICT || last["summary"] != h.committee.summary || last["verdict"] != "Buy" || last["confidence"] != 70.0 {
		t.Fatalf("verdict payload %+v", last)
	}
	if pUp, _ := last["p_up"].(*float64); pUp == nil || math.Abs(*pUp-0.8) > 1e-9 {
		t.Fatalf("p_up %+v", last["p_up"])
	}
}
