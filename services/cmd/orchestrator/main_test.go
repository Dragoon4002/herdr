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

func TestDeriveStatus(t *testing.T) {
	r, s := "x", 80
	st := func(res *string, sc *int) *Stage { return &Stage{Result: res, Score: sc} }
	for _, c := range []struct {
		task Task
		want string
	}{
		{Task{}, "planning"},
		{Task{Stages: []*Stage{st(nil, nil), st(nil, nil)}}, "in_progress"},
		{Task{Stages: []*Stage{st(&r, &s), st(nil, nil)}}, "in_progress"},
		{Task{Stages: []*Stage{st(&r, nil), st(nil, nil)}}, "judging"},
		{Task{Stages: []*Stage{st(&r, &s), st(&r, &s)}}, "judging"},
		{Task{Stages: []*Stage{st(&r, &s), st(&r, &s)}, Split: []int{5000, 5000}, Txs: map[string]string{"proposeSplit": "0x1"}}, "split_proposed"},
	} {
		if got := deriveStatus(&c.task); got != c.want {
			t.Errorf("deriveStatus(%+v) = %s, want %s", c.task, got, c.want)
		}
	}
}
