package trade

import (
	"errors"
	"math/big"
	"testing"

	"github.com/snehendu098/herdr/internal/money"
)

func validSwap() Action {
	return Action{Type: Swap, Venue: VenueSaucerSwap, AssetIn: "USDC", AssetOut: "HBAR", Amount: "5000000", Decimals: 6, Source: "committee"}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Action)
		ok     bool
	}{
		{"valid", func(*Action) {}, true},
		{"unknown type", func(a *Action) { a.Type = "bonzo_borrow" }, false},
		{"unknown venue", func(a *Action) { a.Venue = "binance" }, false},
		{"same asset", func(a *Action) { a.AssetOut = "USDC" }, false},
		{"zero amount", func(a *Action) { a.Amount = "0" }, false},
		{"negative amount", func(a *Action) { a.Amount = "-1" }, false},
		{"fractional units", func(a *Action) { a.Amount = "1.5" }, false},
		{"bad source", func(a *Action) { a.Source = "hacker" }, false},
		{"agent source", func(a *Action) { a.Source = "agent:claude" }, true},
		{"rule source", func(a *Action) { a.Source = "rule:7" }, true},
		{"strategy rule source", func(a *Action) { a.Source = "rule:strategy:7" }, true},
		{"monitor rule source", func(a *Action) { a.Source = "rule:monitor:3" }, true},
		{"rule kind only", func(a *Action) { a.Source = "rule:strategy:" }, false},
		{"bad mode", func(a *Action) { a.Mode = "demo" }, false},
		{"limit needs price", func(a *Action) { a.Type = LimitPlace }, false},
		{"limit with price", func(a *Action) { a.Type = LimitPlace; a.Price = "0.1" }, true},
		{"cancel needs order", func(a *Action) { a.Type = LimitCancel }, false},
		{"bad stop", func(a *Action) { a.Stop = "abc" }, false},
		{"p_up out of range", func(a *Action) { a.PUp = "1.2" }, false},
		{"too many decimals", func(a *Action) { a.Decimals = 40 }, false},
	}
	for _, c := range cases {
		a := validSwap()
		c.mutate(&a)
		err := a.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v want ok=%v", c.name, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalidAction) {
			t.Errorf("%s: err %v not ErrInvalidAction", c.name, err)
		}
	}
}

func TestSide(t *testing.T) {
	buy := validSwap()
	if buy.Side() != Buy {
		t.Fatal("USDC->HBAR should be buy")
	}
	sell := Action{AssetIn: "NVDA", AssetOut: "USDC"}
	if sell.Side() != Sell {
		t.Fatal("NVDA->USDC should be sell")
	}
}

func TestValueUSD(t *testing.T) {
	cases := []struct {
		amount   string
		decimals uint8
		px       string
		want     string
	}{
		{"100000000", 8, "0.25", "0.25"},
		{"5000000", 6, "1", "5"},
		{"12345678", 8, "180.5", "22.283948"},
		{"1", 8, "0.000001", "0"},
	}
	for _, c := range cases {
		px, err := ParsePrice(c.px)
		if err != nil {
			t.Fatal(err)
		}
		amount, err := Units(c.amount, c.decimals)
		if err != nil {
			t.Fatal(err)
		}
		got := ValueUSD(amount, px)
		if got.String() != c.want || got.Decimals() != USD_DECIMALS {
			t.Errorf("%s@%s = %s want %s", c.amount, c.px, got, c.want)
		}
	}
}

func TestQtyForUSD(t *testing.T) {
	px, _ := ParsePrice("0.25")
	got := QtyForUSD(money.MustParse("1", USD_DECIMALS), 8, px)
	if got.Units().String() != "400000000" || got.Decimals() != 8 {
		t.Fatalf("got %s", got)
	}
}

func TestParsePriceRejectsNonPositive(t *testing.T) {
	for _, s := range []string{"0", "-1", "", "1e5", "abc"} {
		if _, err := ParsePrice(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestConservativeRounding(t *testing.T) {
	if got := MinOut(big.NewInt(1000), 33); got.String() != "997" {
		t.Fatalf("minOut %s, want 997 (ceil)", got)
	}
	if got := MinOut(big.NewInt(1000), 0); got.String() != "1000" {
		t.Fatalf("minOut no slippage %s", got)
	}
	notional := NotionalUSD(money.FromUnits(big.NewInt(1), 8), big.NewRat(1, 4))
	if notional.Units().String() != "1" {
		t.Fatalf("notional %s, want one micro-dollar (ceil)", notional.Units())
	}
}
