package riskgate

import (
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/executor/policy"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/money"
)

var now = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func px(s string) Price {
	p, err := trade.ParsePrice(s)
	if err != nil {
		panic(err)
	}
	return Price{Px: p}
}

func units(s string, decimals uint8) money.Amount {
	a, err := trade.Units(s, decimals)
	if err != nil {
		panic(err)
	}
	return a
}

func defaultLimits() policy.Limits {
	l, err := policy.Parse(policy.Defaults())
	if err != nil {
		panic(err)
	}
	return l
}

// $10 USDC buy of HBAR at $0.25 with a 5% stop: passes every default limit.
func baseInput() Input {
	return Input{
		Action: trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR",
			Amount: "10000000", Decimals: 6, Stop: "0.2375", Source: "committee", PUp: "0.8"},
		Limits:        defaultLimits(),
		Mode:          trade.Paper,
		PairSupported: true,
		Prices:        map[string]Price{"HBAR": px("0.25"), "NVDA": px("180")},
		Portfolio: Portfolio{
			Equity:     trade.USD("10000"),
			Peak:       trade.USD("10000"),
			SpentToday: trade.USD("0"),
			Holdings:   map[string]money.Amount{"USDC": units("10000000000", 6), "HBAR": units("0", 8)},
		},
		Now: now,
	}
}

func TestBaselinePasses(t *testing.T) {
	r := Evaluate(baseInput())
	if !r.Passed || r.NeedsApproval {
		t.Fatalf("baseline failed: %+v", r)
	}
	if r.NotionalUSD.String() != "10" {
		t.Fatalf("notional %s", r.NotionalUSD)
	}
	if len(r.Checks) != len(checks) {
		t.Fatalf("checks run %d want %d", len(r.Checks), len(checks))
	}
}

func TestEachCheckFails(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Input)
		want   Code
	}{
		{"paused", func(in *Input) { in.Paused = true }, Paused},
		{"mode mismatch", func(in *Input) { in.Action.Mode = trade.Live }, ModeMismatch},
		{"drawdown", func(in *Input) { in.Portfolio.Equity = trade.USD("8999") }, DrawdownKill},
		{"cooldown", func(in *Input) {
			in.Recent = []Decision{{Asset: "HBAR", Side: trade.Buy, At: now.Add(-10 * time.Minute)}}
		}, Cooldown},
		{"pair unsupported", func(in *Input) { in.PairSupported = false }, PairUnsupported},
		{"sodax key missing", func(in *Input) { in.SODAXKeyMissing = true }, SODAXKeyMissing},
		{"stale out", func(in *Input) { in.Prices["HBAR"] = Price{Px: in.Prices["HBAR"].Px, Stale: true} }, StalePrice},
		{"missing price", func(in *Input) { delete(in.Prices, "HBAR") }, StalePrice},
		{"live needs quote", func(in *Input) { in.Mode = trade.Live }, QuoteUnavailable},
		{"insufficient", func(in *Input) { in.Portfolio.Holdings["USDC"] = units("9999999", 6) }, InsufficientBalance},
		{"per trade", func(in *Input) { in.Action.Amount = "20000001" }, PerTradeCap},
		{"daily", func(in *Input) { in.Portfolio.SpentToday = trade.USD("45") }, DailyCap},
		{"no stop", func(in *Input) { in.Action.Stop = "" }, RiskPerTrade},
		{"stop above entry", func(in *Input) { in.Action.Stop = "0.30" }, RiskPerTrade},
		{"risk too big", func(in *Input) {
			in.Portfolio.Equity, in.Portfolio.Peak = trade.USD("100"), trade.USD("100")
			in.Action.Stop = "0.0001"
		}, RiskPerTrade},
		{"max position", func(in *Input) { in.Portfolio.Holdings["HBAR"] = units("800000000000", 8) }, MaxPosition},
		{"slippage", func(in *Input) { q := units("3900000000", 8); in.QuoteOut = &q }, Slippage},
		{"oracle", func(in *Input) { in.Oracle = map[string]*big.Rat{"HBAR": px("0.27").Px} }, OracleDeviation},
		{"live oracle missing", func(in *Input) {
			q := units("4000000000", 8)
			in.Mode, in.QuoteOut = trade.Live, &q
		}, OracleUnavailable},
		{"forecast", func(in *Input) { in.Action.PUp = "0.69" }, ForecastFilter},
		{"buy without p_up", func(in *Input) { in.Action.PUp = "" }, ForecastFilter},
	}
	for _, c := range cases {
		in := baseInput()
		c.mutate(&in)
		r := Evaluate(in)
		if r.Passed || r.FailedCheck != c.want {
			t.Errorf("%s: got passed=%v failed=%q reason=%q, want %q", c.name, r.Passed, r.FailedCheck, r.Reason, c.want)
		}
		if r.Reason == "" && !r.Passed {
			t.Errorf("%s: empty reason", c.name)
		}
	}
}

func TestForecastOffAndPaperOracleGapPass(t *testing.T) {
	in := baseInput()
	in.Action.PUp, in.Action.Forecast = "", trade.FORECAST_OFF
	if r := Evaluate(in); !r.Passed {
		t.Fatalf("forecast off: %s %s", r.FailedCheck, r.Reason)
	}
}

func TestRuleStrategiesSkipForecastButAgentsDoNot(t *testing.T) {
	in := baseInput()
	in.Action.PUp, in.Action.Source = "", "rule:strategy:7"
	if r := Evaluate(in); !r.Passed {
		t.Fatalf("rule buy: %s %s", r.FailedCheck, r.Reason)
	}
	in.Action.Source = "agent:mcp"
	if r := Evaluate(in); r.Passed || r.FailedCheck != ForecastFilter {
		t.Fatalf("agent buy without p_up passed: %+v", r)
	}
}

func TestUserBuysSkipForecastButCommitteeDoesNot(t *testing.T) {
	in := baseInput()
	in.Action.PUp, in.Action.Source = "0.10", "user"
	if r := Evaluate(in); !r.Passed {
		t.Fatalf("user buy: %s %s", r.FailedCheck, r.Reason)
	}
	in.Action.Source = "committee"
	if r := Evaluate(in); r.Passed || r.FailedCheck != ForecastFilter {
		t.Fatalf("committee buy below p_up passed: %+v", r)
	}
}

func TestCooldownBindsOnlyAIProposals(t *testing.T) {
	in := baseInput()
	in.Recent = []Decision{{Asset: "HBAR", Side: trade.Buy, At: now.Add(-10 * time.Minute)}}
	in.Action.Source = "committee"
	if r := Evaluate(in); r.FailedCheck != Cooldown {
		t.Fatalf("committee re-proposal: %+v", r)
	}
	in.Action.Source = "user"
	if r := Evaluate(in); r.FailedCheck == Cooldown {
		t.Fatalf("user order hit cooldown: %+v", r)
	}
}

func TestStockTradesNeedAnOpenMarket(t *testing.T) {
	in := baseInput()
	in.Action = trade.Action{Type: trade.StockSwap, Venue: trade.VenueSodax, AssetIn: "USDC", AssetOut: "NVDA",
		Amount: "10000000", Decimals: 6, Stop: "170", Source: "user"}
	r := Evaluate(in)
	if r.Passed || r.FailedCheck != MarketClosed || !strings.Contains(r.Reason, "Mon 02:00") {
		t.Fatalf("closed market: %+v", r)
	}
	in.StockMarketOpen = true
	if r := Evaluate(in); !r.Passed {
		t.Fatalf("open market: %s %s", r.FailedCheck, r.Reason)
	}
}

func TestBoundariesPass(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Input)
	}{
		{"exact per trade cap", func(in *Input) { in.Action.Amount = "20000000" }},
		{"exact daily cap", func(in *Input) { in.Portfolio.SpentToday = trade.USD("40") }},
		{"drawdown just under", func(in *Input) { in.Portfolio.Equity = trade.USD("9000.01") }},
		{"cooldown expired", func(in *Input) {
			in.Recent = []Decision{{Asset: "HBAR", Side: trade.Buy, At: now.Add(-31 * time.Minute)}}
		}},
		{"cooldown other side", func(in *Input) {
			in.Recent = []Decision{{Asset: "HBAR", Side: trade.Sell, At: now.Add(-time.Minute)}}
		}},
		{"slippage within", func(in *Input) { q := units("3960000000", 8); in.QuoteOut = &q }},
		{"oracle within", func(in *Input) { in.Oracle = map[string]*big.Rat{"HBAR": px("0.252").Px} }},
		{"forecast at min", func(in *Input) { in.Action.PUp = "0.70" }},
		{"approved skips cooldown", func(in *Input) {
			in.Approved = true
			in.Recent = []Decision{{Asset: "HBAR", Side: trade.Buy, At: now}}
		}},
	}
	for _, c := range cases {
		in := baseInput()
		c.mutate(&in)
		if r := Evaluate(in); !r.Passed {
			t.Errorf("%s: failed %q %q", c.name, r.FailedCheck, r.Reason)
		}
	}
}

func TestSellSkipsDirectionalChecks(t *testing.T) {
	in := baseInput()
	in.Action = trade.Action{Type: trade.Swap, Venue: trade.VenueSaucerSwap, AssetIn: "HBAR", AssetOut: "USDC",
		Amount: "4000000000", Decimals: 8, Source: "committee", PUp: "0.1"}
	in.Portfolio.Holdings["HBAR"] = units("4000000000", 8)
	if r := Evaluate(in); !r.Passed {
		t.Fatalf("sell failed: %q %q", r.FailedCheck, r.Reason)
	}
}

func TestApprovalThreshold(t *testing.T) {
	in := baseInput()
	in.Limits.ApprovalAboveUSD = trade.USD("5")
	r := Evaluate(in)
	if !r.Passed || !r.NeedsApproval {
		t.Fatalf("want needs approval: %+v", r)
	}
	in.Approved = true
	if r := Evaluate(in); r.NeedsApproval {
		t.Fatal("approved action asked again")
	}
}

func TestFirstFailureWins(t *testing.T) {
	in := baseInput()
	in.Paused = true
	in.PairSupported = false
	in.Action.Amount = "99000000"
	r := Evaluate(in)
	if r.FailedCheck != Paused || len(r.Checks) != 1 {
		t.Fatalf("got %q after %d checks", r.FailedCheck, len(r.Checks))
	}
}

func randomInput(rng *rand.Rand) Input {
	in := baseInput()
	in.Paused = rng.IntN(10) == 0
	in.PairSupported = rng.IntN(10) != 0
	in.Action.Amount = strconv.Itoa(1 + rng.IntN(60_000_000))
	in.Portfolio.SpentToday = trade.USD(strconv.Itoa(rng.IntN(60)))
	in.Portfolio.Equity = trade.USD(strconv.Itoa(8000 + rng.IntN(4000)))
	in.Portfolio.Peak = trade.USD("11000")
	if rng.IntN(3) == 0 {
		in.Action.Stop = ""
	}
	return in
}

func TestProperties(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	passed := 0
	for i := range 5000 {
		in := randomInput(rng)
		r := Evaluate(in)
		if r.Passed {
			passed++
		}
		if r2 := Evaluate(in); r2.Passed != r.Passed || r2.FailedCheck != r.FailedCheck {
			t.Fatalf("#%d not deterministic", i)
		}
		if in.Paused && r.FailedCheck != Paused {
			t.Fatalf("#%d paused but %q", i, r.FailedCheck)
		}
		if r.Passed && r.NotionalUSD.Cmp(in.Limits.PerTradeUSD) > 0 {
			t.Fatalf("#%d passed above per-trade cap: %s", i, r.NotionalUSD)
		}
		spent, _ := in.Portfolio.SpentToday.Add(r.NotionalUSD)
		if r.Passed && spent.Cmp(in.Limits.PerDayUSD) > 0 {
			t.Fatalf("#%d passed above daily cap", i)
		}
		if r.Passed && in.Action.Stop == "" {
			t.Fatalf("#%d buy passed without stop", i)
		}
		if !r.Passed && r.Checks[len(r.Checks)-1].Passed {
			t.Fatalf("#%d last check passed on failure", i)
		}
	}
	if passed == 0 || passed == 5000 {
		t.Fatalf("degenerate sample: %d passed", passed)
	}
}

func TestSmallerTradeNeverFailsCaps(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 2000 {
		in := randomInput(rng)
		in.Paused, in.PairSupported = false, true
		if !Evaluate(in).Passed {
			continue
		}
		smaller := in
		smaller.Action.Amount = strconv.Itoa(1 + rng.IntN(10))
		if r := Evaluate(smaller); !r.Passed {
			t.Fatalf("smaller trade failed %q", r.FailedCheck)
		}
	}
}
