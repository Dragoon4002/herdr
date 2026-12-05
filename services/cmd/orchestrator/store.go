package main

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"paycall/services/connectors"
)

var pool *pgxpool.Pool

// caller holds mu. The in-memory map stays the working copy; Postgres makes it survive restarts.
func save(t *Task) {
	if err := persist(t); err != nil {
		logf("save task %d failed %v", t.TaskID, err)
	}
}

func modelName() string {
	if llm == nil {
		return "stub"
	}
	return llm.Name()
}

func persist(t *Task) error {
	var split []int32
	for _, v := range t.Split {
		split = append(split, int32(v))
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into tasks (id, spec, connectors, status, error, plan_hash, split, txs, planner, model)
			values ($1, nullif($2, ''), $3, $4, nullif($5, ''), nullif($6, ''), $7, $8, 'adk-llmagent', $9)
			on conflict (id) do update set spec = coalesce(excluded.spec, tasks.spec), connectors = excluded.connectors,
				status = excluded.status, error = excluded.error, plan_hash = excluded.plan_hash, split = excluded.split,
				txs = excluded.txs, planner = excluded.planner, model = excluded.model, updated_at = now()`,
			t.TaskID, t.Spec, connectors.FromSpec(t.Spec), t.Status, t.Error, t.PlanHash, split, t.Txs, modelName())
		if err != nil {
			return err
		}
		for i, s := range t.Stages {
			var h *string
			if s.Result != nil {
				x := hash(*s.Result)
				h = &x
			}
			if _, err := tx.Exec(ctx, `insert into stages (task_id, idx, agent, title, instructions, connectors, output, output_hash, score, rationale, submitted_at)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, case when $7::text is null then null else now() end)
				on conflict (task_id, idx) do update set agent = excluded.agent, title = excluded.title, instructions = excluded.instructions,
					connectors = excluded.connectors, output = excluded.output, output_hash = excluded.output_hash, score = excluded.score,
					rationale = excluded.rationale, submitted_at = coalesce(stages.submitted_at, excluded.submitted_at)`,
				t.TaskID, i, s.Agent, s.Title, s.Instructions, nonNil(s.Connectors), s.Result, h, s.Score, s.Rationale); err != nil {
				return err
			}
		}
		return nil
	})
}

// scan targets are reused across rows
func clone(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Tasks this orchestrator touched, plus funded tasks whose spec the API stored while we were down.
func load() (map[int]*Task, error) {
	out := map[int]*Task{}
	rows, _ := pool.Query(ctx, `select id, spec, coalesce(status, ''), coalesce(error, ''), coalesce(plan_hash, ''), split, txs
		from tasks where spec is not null and (status is not null or state = 'Funded')`)
	var id int
	var spec, status, errS, planHash string
	var split []int32
	var txs map[string]string
	if _, err := pgx.ForEachRow(rows, []any{&id, &spec, &status, &errS, &planHash, &split, &txs}, func() error {
		t := &Task{TaskID: id, Spec: spec, Status: status, Error: errS, PlanHash: planHash, Txs: txs, Stages: []*Stage{}}
		for _, v := range split {
			t.Split = append(t.Split, int(v))
		}
		if t.Txs == nil {
			t.Txs = map[string]string{}
		}
		txs = nil // else the next row's json decodes into this task's map
		out[id] = t
		return nil
	}); err != nil {
		return nil, err
	}
	rows, _ = pool.Query(ctx, `select task_id, agent, title, instructions, connectors, output, score, rationale from stages order by task_id, idx`)
	var agent, title, instr string
	var conns []string
	var output, rationale *string
	var score *int32
	_, err := pgx.ForEachRow(rows, []any{&id, &agent, &title, &instr, &conns, &output, &score, &rationale}, func() error {
		t := out[id]
		if t == nil {
			return nil
		}
		st := &Stage{Agent: agent, Title: title, Instructions: instr, Result: clone(output), Rationale: clone(rationale)}
		if len(conns) > 0 {
			st.Connectors = append([]string{}, conns...)
		}
		if score != nil {
			v := int(*score)
			st.Score = &v
		}
		t.Stages = append(t.Stages, st)
		return nil
	})
	for _, t := range out {
		if len(t.Stages) == 0 {
			t.Stages = nil
		}
		if t.Status == "" {
			t.Status = deriveStatus(t)
		}
	}
	return out, err
}
