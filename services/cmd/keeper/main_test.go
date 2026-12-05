package main

import "testing"

func TestDecisions(t *testing.T) {
	for _, c := range []struct {
		name           string
		state          uint8
		ruled          []bool
		now, deadline  uint64
		final, resolve bool
	}{
		{"split in window", splitProposed, nil, 100, 100, false, true},
		{"split past window", splitProposed, nil, 101, 100, true, true},
		{"disputed past window", disputed, nil, 101, 100, false, true},
		{"partial rulings in window", disputed, []bool{true, false}, 50, 100, false, false},
		{"partial rulings past window", disputed, []bool{true, false}, 101, 100, false, true},
		{"all ruled in window", disputed, []bool{true, true}, 50, 100, false, true},
	} {
		if got := shouldFinalize(c.state, c.now, c.deadline); got != c.final {
			t.Errorf("%s: finalize=%v", c.name, got)
		}
		if got := shouldResolve(c.ruled, c.now, c.deadline); got != c.resolve {
			t.Errorf("%s: resolve=%v", c.name, got)
		}
	}
}
