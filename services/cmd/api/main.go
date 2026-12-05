package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"paycall/services/chain"
	"paycall/services/connectors"
	"paycall/services/db"
)

type obj = map[string]any

var (
	orch     = chain.Env("ORCHESTRATOR_URL", "http://127.0.0.1:8081")
	accounts string
	pool     *pgxpool.Pool

	mu   sync.Mutex // guards subs
	subs = map[chan Ev]bool{}
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func bloxOf(addr common.Address) json.RawMessage {
	var f struct{ Accounts map[string]json.RawMessage }
	if b, err := os.ReadFile(accounts); err == nil {
		json.Unmarshal(b, &f)
	}
	for _, a := range f.Accounts {
		var x struct{ Address string }
		json.Unmarshal(a, &x)
		if strings.EqualFold(x.Address, addr.Hex()) {
			return a
		}
	}
	return nil
}

const agentCols = `id, name, label, owner, wallet, runtime, token, pool_id, reputation, usdc::text, pending_tasks, records, skills, connectors, updated_block`

func agentRows(ctx context.Context, where string, args ...any) []obj {
	rows, _ := pool.Query(ctx, `select `+agentCols+` from agents where `+where+` order by id`, args...)
	return must(pgx.CollectRows(rows, func(r pgx.CollectableRow) (obj, error) {
		var id, pending, block int64
		var rep int
		var name, label, owner, wallet, runtime, token, poolID, usdc string
		var recs map[string]string
		var skills, conns []string
		err := r.Scan(&id, &name, &label, &owner, &wallet, &runtime, &token, &poolID, &rep, &usdc, &pending, &recs, &skills, &conns, &block)
		return obj{
			"id": id, "name": name, "label": label, "owner": owner, "wallet": wallet, "runtime": runtime,
			"token": token, "poolId": poolID, "reputation": rep, "usdc": usdc, "pendingTasks": pending,
			"records": recs, "bloxchain": bloxOf(common.HexToAddress(wallet)),
			"skills": skills, "connectors": conns, "updatedBlock": block,
		}, err
	}))
}

// GET /agents filters: connector/skill repeatable or comma-separated (all must match), owner exact
func agentFilter(q url.Values) (string, []any, error) {
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if c := q["connector"]; len(c) > 0 {
		ids := connectors.Parse(strings.Join(c, ","))
		if err := connectors.Validate(ids); err != nil {
			return "", nil, err
		}
		add("connectors @> $%d", ids)
	}
	if s := q["skill"]; len(s) > 0 {
		add("skills @> $%d", connectors.Parse(strings.Join(s, ",")))
	}
	if o := q.Get("owner"); o != "" {
		add("lower(owner) = lower($%d)", o)
	}
	return strings.Join(where, " and "), args, nil
}

func events(ctx context.Context, where string, args ...any) []Ev {
	rows, _ := pool.Query(ctx, `select name, contract, block, tx, log_index, task_id, args from events where `+where+` order by block, log_index`, args...)
	return must(pgx.CollectRows(rows, func(r pgx.CollectableRow) (Ev, error) {
		var e Ev
		var b, li int64
		err := r.Scan(&e.Type, &e.Contract, &b, &e.Tx, &li, &e.TaskID, &e.Args)
		e.Block, e.LogIndex = uint64(b), uint(li)
		return e, err
	}))
}

func resolvers(ctx context.Context) []obj {
	slashes := events(ctx, "name = 'Slashed'")
	out := []obj{}
	for _, e := range events(ctx, "name = 'ResolverRegistered'") {
		w := e.Args["wallet"].(string)
		slashed := []obj{}
		for _, x := range slashes {
			if x.Args["resolver"] == w {
				slashed = append(slashed, obj{"taskId": x.TaskID, "amount": x.Args["amount"], "tx": x.Tx})
			}
		}
		addr := common.HexToAddress(w)
		out = append(out, obj{
			"name": e.Args["label"].(string) + ".resolvers." + chain.Parent, "wallet": w,
			"stake":   must(chain.Read[*big.Int](chain.Staking, "stakeOf", addr)).String(),
			"busy":    must(chain.Read[*big.Int](chain.Staking, "busy", addr)).Int64(),
			"slashed": slashed, "bloxchain": bloxOf(addr),
		})
	}
	return out
}

func ints[T uint8 | uint16 | int32 | int64](xs []T) []int64 {
	out := make([]int64, len(xs))
	for i, x := range xs {
		out[i] = int64(x)
	}
	return out
}

// live onchain state + Postgres (spec, orchestrator plan/outputs, indexed events)
func task(ctx context.Context, id int64) obj {
	bid := big.NewInt(id)
	t := must(chain.GetTask(bid))
	var spec, status, oerr *string
	var split []int32
	txs := map[string]string{}
	conns := []string{}
	err := pool.QueryRow(ctx, `select spec, status, error, split, txs, connectors from tasks where id = $1`, id).Scan(&spec, &status, &oerr, &split, &txs, &conns)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		panic(err)
	}
	evs, approvals, settlement := events(ctx, "task_id = $1", id), []obj{}, []obj{}
	for _, e := range evs {
		switch e.Type {
		case "Approved":
			approvals = append(approvals, obj{"by": e.Args["by"], "tx": e.Tx})
		case "Payout", "Settled", "DisputeResolved", "Slashed", "Rewarded":
			settlement = append(settlement, obj{"type": e.Type, "tx": e.Tx, "args": e.Args})
		}
	}
	var dispute obj
	if d := must(chain.GetDispute(bid)); len(d.Resolvers) > 0 {
		rs := []obj{}
		for _, r := range d.Resolvers {
			rs = append(rs, obj{"resolver": r.Hex(), "ruling": ints(must(chain.Read[[]uint16](chain.Staking, "rulingOf", bid, r)))})
		}
		dispute = obj{"deadline": d.Deadline, "done": d.Done, "resolvers": rs}
	}
	planned := map[int]obj{}
	rows, _ := pool.Query(ctx, `select idx, agent, title, instructions, connectors, output, score, rationale from stages where task_id = $1`, id)
	var idx int
	var agent, title, instr string
	var sc []string
	var output, rationale *string
	var score *int32
	must(pgx.ForEachRow(rows, []any{&idx, &agent, &title, &instr, &sc, &output, &score, &rationale}, func() error {
		s := obj{"agent": agent, "title": title, "instructions": instr}
		if len(sc) > 0 {
			s["connectors"] = sc
		}
		// absent keys stay absent, like JSON.stringify dropping undefined
		if output != nil {
			s["output"] = *output
		}
		if rationale != nil {
			s["rationale"] = *rationale
		}
		if score != nil {
			s["score"] = *score
		}
		planned[idx] = s
		return nil
	}))
	stages := []obj{}
	for i, aid := range t.Agents {
		st := obj{"index": i, "agentId": aid.Int64(), "resultHash": hexutil.Encode(t.Results[i][:]), "status": "pending"}
		if t.Results[i] != ([32]byte{}) {
			st["status"] = "submitted"
		}
		for k, v := range planned[i] {
			st[k] = v
		}
		if st["score"] == nil && i < len(t.Scores) {
			st["score"] = t.Scores[i]
		}
		stages = append(stages, st)
	}
	var proposed any
	if split != nil {
		proposed = ints(split)
	}
	return obj{
		"id": id, "state": chain.TaskStates[t.State], "creator": t.Creator.Hex(), "bounty": t.Bounty.String(),
		"specHash": hexutil.Encode(t.Spec[:]), "planHash": hexutil.Encode(t.Plan[:]), "deadline": t.Deadline,
		"spec": spec, "connectors": conns, "orchestratorStatus": status, "orchestratorError": oerr,
		"agents": bigs(t.Agents), "stages": stages, "scores": ints(t.Scores), "proposedSplit": proposed,
		"split": ints(t.Split), "approvals": approvals, "dispute": dispute, "settlement": settlement,
		"orchestratorTxs": txs, "events": evs,
	}
}

func taskCount() int64 { return must(chain.Read[*big.Int](chain.Escrow, "taskCount")).Int64() }

func writeJSON(w http.ResponseWriter, status int, b any) {
	w.Header().Set("content-type", "application/json")
	w.Header().Set("access-control-allow-origin", "*")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(b)
}

var notFound = obj{"error": "not found"}

func bad(format string, a ...any) (int, any) { return 400, obj{"error": fmt.Sprintf(format, a...)} }

func route(mux *http.ServeMux, pattern string, f func(*http.Request) (int, any)) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				writeJSON(w, 500, obj{"error": fmt.Sprint(e)})
			}
		}()
		status, body := f(r)
		writeJSON(w, status, body)
	})
}

func decodeBody(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func taskID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id >= 1 && id <= taskCount()
}

func run(r *http.Request) (int, any) {
	id, ok := taskID(r)
	if !ok {
		return 404, notFound
	}
	var body struct {
		Spec string `json:"spec"`
	}
	decodeBody(r, &body)
	ctx := r.Context()
	if body.Spec != "" {
		t := must(chain.GetTask(big.NewInt(id)))
		if db.CheckText(body.Spec, t.Spec) != nil {
			return bad("spec does not match onchain hash")
		}
		required := connectors.FromSpec(body.Spec)
		if err := connectors.Validate(required); err != nil {
			return bad("%v", err)
		}
		if missing := must(teamMissing(t.Agents, required)); len(missing) > 0 {
			return 400, obj{"error": "team cannot cover required connectors", "missing": missing}
		}
		must(0, syncTask(ctx, id))
		must(pool.Exec(ctx, `update tasks set spec = $2, connectors = $3, updated_at = now() where id = $1`, id, body.Spec, required))
	}
	var spec *string
	pool.QueryRow(ctx, `select spec from tasks where id = $1`, id).Scan(&spec)
	req := must(json.Marshal(struct {
		TaskID int64   `json:"taskId"`
		Spec   *string `json:"spec,omitempty"`
	}{id, spec}))
	res, err := http.Post(orch+"/run", "application/json", bytes.NewReader(req))
	if err != nil {
		// spec is stored: the orchestrator plans it on its next start
		return 502, obj{"error": "orchestrator unreachable: " + err.Error(), "specStored": spec != nil}
	}
	defer res.Body.Close()
	var out json.RawMessage
	must(0, json.NewDecoder(res.Body).Decode(&out))
	return res.StatusCode, out
}

func sse(w http.ResponseWriter, r *http.Request) {
	ch := make(chan Ev, 1024)
	mu.Lock()
	subs[ch] = true
	mu.Unlock()
	defer func() { mu.Lock(); delete(subs, ch); mu.Unlock() }()
	var replay []Ev
	if r.URL.Query().Has("replay") {
		replay = events(r.Context(), "true")
	}

	h := w.Header()
	h.Set("content-type", "text/event-stream")
	h.Set("cache-control", "no-cache")
	h.Set("access-control-allow-origin", "*")
	rc := http.NewResponseController(w)
	send := func(e Ev) { fmt.Fprintf(w, "data: %s\n\n", must(json.Marshal(e))) }
	w.WriteHeader(200)
	seen := map[string]bool{}
	for _, e := range replay {
		seen[fmt.Sprintf("%s:%d", e.Tx, e.LogIndex)] = true
		send(e)
	}
	rc.Flush()
	for {
		select {
		case e := <-ch:
			if !seen[fmt.Sprintf("%s:%d", e.Tx, e.LogIndex)] { // subscribed before the replay query: may overlap
				send(e)
				rc.Flush()
			}
		case <-r.Context().Done():
			return
		}
	}
}

func main() {
	ctx := context.Background()
	chain.Init()
	pool = must(db.Open(ctx, os.Getenv("DATABASE_URL")))
	accounts = chain.Env("ACCOUNTS_FILE", filepath.Join(chain.Root, "contracts", "deployments", "anvil.accounts.json"))
	var acc struct{ Relayer common.Address }
	if b, err := os.ReadFile(accounts); err == nil {
		json.Unmarshal(b, &acc)
	}
	broadcaster = acc.Relayer
	names[chain.Escrow.Addr], names[chain.Staking.Addr], names[chain.Registry.Addr] = "escrow", "staking", "registry"
	go runIndexer(ctx)

	mux := http.NewServeMux()
	route(mux, "GET /health", func(r *http.Request) (int, any) {
		var n, block int64
		pool.QueryRow(r.Context(), `select (select count(*) from events), coalesce((select block from cursors where stream = 'logs'), 0)`).Scan(&n, &block)
		return 200, obj{"ok": true, "events": n, "block": block}
	})
	route(mux, "GET /connectors", func(*http.Request) (int, any) { return 200, connectors.Catalog })
	route(mux, "GET /agents", func(r *http.Request) (int, any) {
		where, args, err := agentFilter(r.URL.Query())
		if err != nil {
			return bad("%v", err)
		}
		return 200, agentRows(r.Context(), where, args...)
	})
	route(mux, "GET /agents/{name}", func(r *http.Request) (int, any) {
		p := r.PathValue("name")
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			id = -1
		}
		if a := agentRows(r.Context(), "label = $1 or id = $2", strings.Split(p, ".")[0], id); len(a) > 0 {
			return 200, a[0]
		}
		return 404, notFound
	})
	route(mux, "GET /owners/{addr}/agents", func(r *http.Request) (int, any) {
		return 200, agentRows(r.Context(), "lower(owner) = lower($1)", r.PathValue("addr"))
	})
	route(mux, "GET /owners/{addr}/tasks", func(r *http.Request) (int, any) {
		rows, _ := pool.Query(r.Context(), `select id from tasks where lower(creator) = lower($1)
			or team && coalesce((select array_agg(id) from agents where lower(owner) = lower($1)), '{}') order by id`, r.PathValue("addr"))
		out := []obj{}
		for _, id := range must(pgx.CollectRows(rows, pgx.RowTo[int64])) {
			out = append(out, task(r.Context(), id))
		}
		return 200, out
	})
	route(mux, "GET /accounts/{addr}/metatx", func(r *http.Request) (int, any) {
		rows, _ := pool.Query(r.Context(), `select tx, block, account, ok, input, revert from metatx where lower(account) = lower($1) order by block, tx`, r.PathValue("addr"))
		return 200, must(pgx.CollectRows(rows, func(r pgx.CollectableRow) (obj, error) {
			var tx, account, input string
			var block int64
			var ok bool
			var revert *string
			err := r.Scan(&tx, &block, &account, &ok, &input, &revert)
			m := obj{"tx": tx, "block": block, "account": account, "ok": ok, "input": input}
			if revert != nil {
				m["revert"] = *revert
			}
			return m, err
		}))
	})
	route(mux, "GET /resolvers", func(r *http.Request) (int, any) { return 200, resolvers(r.Context()) })
	route(mux, "GET /tasks", func(r *http.Request) (int, any) {
		out := []obj{}
		for i, n := int64(1), taskCount(); i <= n; i++ {
			out = append(out, task(r.Context(), i))
		}
		return 200, out
	})
	route(mux, "GET /tasks/{id}", func(r *http.Request) (int, any) {
		id, ok := taskID(r)
		if !ok {
			return 404, notFound
		}
		return 200, task(r.Context(), id)
	})
	route(mux, "POST /tasks/{id}/run", run)
	route(mux, "POST /onboarding/validate", validate)
	route(mux, "POST /tx/register-agent", txRegisterAgent)
	route(mux, "POST /tx/set-text", txSetText)
	route(mux, "POST /tx/create-task", txCreateTask)
	mux.HandleFunc("OPTIONS /", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("access-control-allow-origin", "*")
		h.Set("access-control-allow-methods", "GET, POST")
		h.Set("access-control-allow-headers", "content-type")
		w.WriteHeader(204)
	})
	route(mux, "/", func(*http.Request) (int, any) { return 404, notFound })
	mux.HandleFunc("GET /events", sse)

	port := chain.Env("API_PORT", "8080")
	chain.Log("api", fmt.Sprintf(":%s orchestrator %s", port, orch))
	panic(http.ListenAndServe(":"+port, mux))
}
