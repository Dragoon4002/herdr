package policy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/trade"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		key, old, new string
		want          Direction
	}{
		{PerTradeUSD, "20", "10", Tighten},
		{PerTradeUSD, "20", "30", Loosen},
		{PerTradeUSD, "20", "20.00", Same},
		{ForecastPUpMin, "0.70", "0.80", Tighten},
		{ForecastPUpMin, "0.70", "0.60", Loosen},
		{CooldownSec, "1800", "3600", Tighten},
		{DrawdownKillBps, "1000", "500", Tighten},
		{SlippageBps, "100", "200", Loosen},
	}
	for _, c := range cases {
		got, err := Classify(c.key, c.old, c.new)
		if err != nil || got != c.want {
			t.Errorf("%s %s->%s = %v,%v want %v", c.key, c.old, c.new, got, err, c.want)
		}
	}
}

func TestValidateRejectsUnknownAndBadValues(t *testing.T) {
	for key, value := range map[string]string{"leverage": "2", PerTradeUSD: "-5", SlippageBps: "1.5", RiskPerTradeBps: "20000", ForecastPUpMin: "2"} {
		if err := ValidateChange(key, value); !errors.Is(err, ErrInvalidLimit) {
			t.Errorf("%s=%s: err %v", key, value, err)
		}
	}
}

func TestDefaultsParse(t *testing.T) {
	l, err := Parse(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if l.PerTradeUSD.String() != "20" || l.RiskPerTradeBps != 100 || l.Cooldown != 30*time.Minute {
		t.Fatalf("defaults %+v", l)
	}
}

func eventsOf(t *testing.T, pool *pgxpool.Pool, typ string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM shared.events WHERE type=$1`, typ).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLimitsStore(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()

	t.Run("tighten applies, loosen pends", func(t *testing.T) {
		res, err := Propose(ctx, pool, map[string]string{PerTradeUSD: "10", PerDayUSD: "80"}, "agent:claude")
		if err != nil {
			t.Fatal(err)
		}
		if res.Applied[PerTradeUSD] != "10" || len(res.Pending) != 1 || res.Pending[0].Key != PerDayUSD {
			t.Fatalf("result %+v", res)
		}
		values, _ := Load(ctx, pool)
		if values[PerTradeUSD] != "10" || values[PerDayUSD] != "50" {
			t.Fatalf("values %v", values)
		}
		if eventsOf(t, pool, events.LimitsChanged) != 1 {
			t.Fatal("limits.changed not published")
		}
	})

	t.Run("confirm applies pending", func(t *testing.T) {
		pending, _ := Pending(ctx, pool)
		if len(pending) != 1 {
			t.Fatalf("pending %v", pending)
		}
		if _, err := Confirm(ctx, pool, pending[0].ID, "user"); err != nil {
			t.Fatal(err)
		}
		values, _ := Load(ctx, pool)
		if values[PerDayUSD] != "80" {
			t.Fatalf("not applied: %v", values)
		}
		if _, err := Confirm(ctx, pool, pending[0].ID, "user"); !errors.Is(err, ErrNotPending) {
			t.Fatalf("double confirm err %v", err)
		}
	})

	t.Run("reserved state keys hidden", func(t *testing.T) {
		if err := SetPaused(ctx, pool, true, "user"); err != nil {
			t.Fatal(err)
		}
		values, _ := Load(ctx, pool)
		for k := range values {
			if _, ok := Defaults()[k]; !ok {
				t.Fatalf("state key leaked: %s", k)
			}
		}
		paused, _ := Paused(ctx, pool)
		if !paused {
			t.Fatal("not paused")
		}
	})
}

func TestModeStore(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	if m, _ := CurrentMode(ctx, pool); m != trade.Paper {
		t.Fatalf("default mode %s", m)
	}
	res, err := ProposeMode(ctx, pool, trade.Live, "agent:claude")
	if err != nil || res.Applied || res.PendingID == nil {
		t.Fatalf("agent live proposal %+v %v", res, err)
	}
	if err := GoLive(ctx, pool, "user", "go live"); !errors.Is(err, ErrConfirmation) {
		t.Fatalf("wrong phrase err %v", err)
	}
	if err := GoLive(ctx, pool, "user", GO_LIVE_PHRASE); err != nil {
		t.Fatal(err)
	}
	if m, _ := CurrentMode(ctx, pool); m != trade.Live {
		t.Fatal("not live")
	}
	if p, _ := PendingMode(ctx, pool); p != nil {
		t.Fatalf("pending left: %+v", p)
	}
	res, err = ProposeMode(ctx, pool, trade.Paper, "agent:claude")
	if err != nil || !res.Applied {
		t.Fatalf("back to paper should apply: %+v %v", res, err)
	}
	if eventsOf(t, pool, events.ModeChanged) != 2 {
		t.Fatal("mode.changed count")
	}
}

func TestPeakEquity(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	for _, v := range []string{"100", "150", "120"} {
		if _, err := RecordEquity(ctx, pool, trade.Paper, trade.USD(v)); err != nil {
			t.Fatal(err)
		}
	}
	peak, err := RecordEquity(ctx, pool, trade.Paper, trade.USD("90"))
	if err != nil || peak.String() != "150" {
		t.Fatalf("peak %s %v", peak, err)
	}
}

func TestConfirmRejectsStaleChange(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	p, err := Propose(ctx, pool, map[string]string{PerTradeUSD: "40"}, "agent:x")
	if err != nil || len(p.Pending) != 1 {
		t.Fatalf("propose %+v %v", p, err)
	}
	if _, err := Propose(ctx, pool, map[string]string{PerTradeUSD: "10"}, "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := Confirm(ctx, pool, p.Pending[0].ID, "user"); !errors.Is(err, ErrLimitChanged) {
		t.Fatalf("err %v", err)
	}
	values, _ := Load(ctx, pool)
	if values[PerTradeUSD] != "10" {
		t.Fatalf("stale change applied: %v", values[PerTradeUSD])
	}
	if pending, _ := Pending(ctx, pool); len(pending) != 0 {
		t.Fatalf("stale change still pending: %+v", pending)
	}
}
