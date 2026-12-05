package main

import (
	"reflect"
	"slices"
	"testing"

	"paycall/services/connectors"
	"paycall/services/db"
)

func TestCheckPlan(t *testing.T) {
	team := []member{{Name: "r", Connectors: []string{"web"}}, {Name: "w", Connectors: []string{"github", "notion"}}}
	st := func(c ...[]string) []planStage {
		out := []planStage{}
		for _, x := range c {
			out = append(out, planStage{Connectors: x})
		}
		return out
	}
	for _, c := range []struct {
		name     string
		stages   []planStage
		required []string
		ok       bool
	}{
		{"nothing required", st(nil, nil), nil, true},
		{"covered", st([]string{"web"}, []string{"github"}), []string{"github", "web"}, true},
		{"stage uses connector its agent lacks", st([]string{"github"}, nil), []string{"github"}, false},
		{"required not assigned", st([]string{"web"}, nil), []string{"github"}, false},
		{"extra own connector ok", st(nil, []string{"notion", "github"}), []string{"github"}, true},
	} {
		if err := checkPlan(c.stages, team, c.required); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// integration: state written by save() is what a restarted orchestrator resumes from
func TestPersistLoad(t *testing.T) {
	pool = db.Scratch(t)
	if err := db.Migrate(ctx, pool, db.Migrations); err != nil {
		t.Fatal(err)
	}
	out, sc, why := "draft", 80, "good"
	spec := connectors.Spec("ship it", []string{"github"})
	in := &Task{TaskID: 7, Spec: spec, PlanHash: "0xabc", Status: "judging", Txs: map[string]string{"setPlan": "0x1"}, Stages: []*Stage{
		{Agent: "writer.agents.paycall.eth", Title: "t0", Instructions: "i0", Result: &out, Score: &sc, Rationale: &why, Connectors: []string{"github"}},
		{Agent: "analyst.agents.paycall.eth", Title: "t1", Instructions: "i1"},
	}}
	save(in)
	in.Split = []int{5000, 5000}
	save(in)
	// funded task whose spec the API stored while the orchestrator was down -> picked up for planning
	must(pool.Exec(ctx, `insert into tasks (id, spec, state) values (8, 'plain spec', 'Funded'), (9, 'old', 'Settled')`))
	got := must(load())
	if !reflect.DeepEqual(got[7], in) {
		t.Errorf("roundtrip:\n got %s\nwant %s", jsonJS(got[7]), jsonJS(in))
	}
	if got[8] == nil || got[8].Status != "planning" || got[9] != nil {
		t.Errorf("pickup: 8=%+v 9=%+v", got[8], got[9])
	}
	var h string
	pool.QueryRow(ctx, `select output_hash from stages where task_id = 7 and idx = 0`).Scan(&h)
	if h != hash(out) {
		t.Errorf("output_hash %s", h)
	}
}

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
