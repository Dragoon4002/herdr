package monitor

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func below(threshold, band float64) *Monitor {
	return &Monitor{Condition: Condition{Asset: "HBAR", Op: OpLt, Price: threshold, BandPct: band}, Cooldown: time.Minute, Status: StatusArmed}
}

func countFires(m *Monitor, prices []float64, step time.Duration) int {
	fires := 0
	for i, px := range prices {
		if m.Observe(px, t0.Add(time.Duration(i)*step)) {
			fires++
		}
	}
	return fires
}

func TestFlappingPriceFiresOnce(t *testing.T) {
	m := below(100, 2)
	// Oscillates around 100 but never clears the 2% band (102).
	fires := countFires(m, []float64{101, 99, 101, 99.5, 100.5, 98, 101.9, 99}, time.Hour)
	if fires != 1 || m.Status != StatusFired {
		t.Fatalf("fires %d status %s", fires, m.Status)
	}
}

func TestRearmsAfterClearingBand(t *testing.T) {
	m := below(100, 2)
	fires := countFires(m, []float64{99, 103, 99}, time.Hour)
	if fires != 2 {
		t.Fatalf("fires %d", fires)
	}
}

func TestCooldownBlocksRefireAfterRearm(t *testing.T) {
	m := below(100, 2)
	fires := countFires(m, []float64{99, 103, 99, 99, 99}, 20*time.Second)
	// Re-armed at 20s, condition true again at 40s (< 1m cooldown), fires at 60s.
	if fires != 2 || !m.LastFired.Equal(t0.Add(60*time.Second)) {
		t.Fatalf("fires %d last %v", fires, m.LastFired)
	}
}

// A trigger suppressed by cooldown is not queued: after cooldown it fires only on a tick where the condition holds.
func TestCooldownDoesNotQueueSuppressedTrigger(t *testing.T) {
	m := below(100, 2)
	steps := []struct {
		at   time.Duration
		px   float64
		fire bool
	}{
		{0, 99, true},
		{10 * time.Second, 103, false},
		{20 * time.Second, 99, false},
		{70 * time.Second, 101, false},
		{80 * time.Second, 99, true},
	}
	for _, s := range steps {
		if got := m.Observe(s.px, t0.Add(s.at)); got != s.fire {
			t.Fatalf("at %v px %v: fired=%v want %v", s.at, s.px, got, s.fire)
		}
	}
}

func TestAboveCondition(t *testing.T) {
	m := &Monitor{Condition: Condition{Asset: "HBAR", Op: OpGt, Price: 10, BandPct: 10}, Status: StatusArmed}
	if fires := countFires(m, []float64{9, 11, 9.5, 11, 8.9, 11}, time.Hour); fires != 2 {
		t.Fatalf("fires %d", fires)
	}
}

func TestDisabledNeverFires(t *testing.T) {
	m := below(100, 0)
	m.Status = StatusDisabled
	if m.Observe(1, t0) {
		t.Fatal("disabled fired")
	}
}

func TestConditionValidate(t *testing.T) {
	bad := []Condition{{}, {Asset: "HBAR", Op: "eq", Price: 1}, {Asset: "HBAR", Op: OpLt, Price: 0}, {Asset: "HBAR", Op: OpLt, Price: 1, BandPct: 60}}
	for _, c := range bad {
		if c.Validate() == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
	if err := (Condition{Asset: "HBAR", Op: OpGt, Price: 1, BandPct: 1}).Validate(); err != nil {
		t.Fatal(err)
	}
}
