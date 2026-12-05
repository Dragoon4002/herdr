package main

import (
	"slices"
	"testing"
)

func TestSplitAndScore(t *testing.T) {
	for _, c := range []struct{ in, want []int }{
		{[]int{80, 80, 80}, []int{3333, 3333, 3334}},
		{[]int{100, 0, 50}, []int{6666, 0, 3334}},
		{[]int{0, 0}, []int{5000, 5000}},
		{[]int{-5, 10}, []int{0, 10000}},
		{[]int{0, 0, 0}, []int{3333, 3333, 3334}},
	} {
		if got := bps(c.in); !slices.Equal(got, c.want) {
			t.Errorf("bps(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	for in, want := range map[float64]int{-3: 0, 0: 0, 79.5: 80, 79.4: 79, 100: 100, 250: 100, -0.5: 0} {
		if got := clampScore(in); got != want {
			t.Errorf("clampScore(%v) = %d, want %d", in, got, want)
		}
	}
}
