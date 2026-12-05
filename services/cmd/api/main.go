package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rpc"

	"paycall/services/chain"
)

type Ev struct {
	Type     string         `json:"type"`
	Contract string         `json:"contract"`
	Block    uint64         `json:"block"`
	Tx       string         `json:"tx"`
	TaskID   *int64         `json:"taskId,omitempty"`
	Args     map[string]any `json:"args"`
}

type obj = map[string]any

var (
	orch     = chain.Env("ORCHESTRATOR_URL", "http://127.0.0.1:8081")
	dbPath   string
	accounts string

	mu      sync.Mutex // guards events, metaTxs, subs, db
	events  []Ev
	metaTxs []obj
	subs    = map[chan Ev]bool{}

	broadcaster common.Address
	bNonce      *uint64
	// ponytail: JSON file db (spec text only); sqlite if more than specs
	db = struct {
		Specs map[string]string `json:"specs"`
	}{map[string]string{}}
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// viem-compatible JSON: big ints as strings, checksummed addrs, hex bytes
func plain(t abi.Type, v any) any {
	if h, ok := v.(common.Hash); ok { // indexed dynamic arg = topic hash
		return h.Hex()
	}
	rv := reflect.ValueOf(v)
	switch t.T {
	case abi.AddressTy:
		return v.(common.Address).Hex()
	case abi.SliceTy, abi.ArrayTy:
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = plain(*t.Elem, rv.Index(i).Interface())
		}
		return out
	case abi.FixedBytesTy, abi.BytesTy:
		b := make([]byte, rv.Len())
		reflect.Copy(reflect.ValueOf(b), rv)
		return hexutil.Encode(b)
	case abi.UintTy, abi.IntTy:
		if t.Size > 48 {
			return fmt.Sprint(v)
		}
	}
	return v
}

var names = map[common.Address]string{}

func decode(l types.Log) (Ev, bool) {
	name := names[l.Address]
	c := map[string]chain.Contract{"escrow": chain.Escrow, "staking": chain.Staking, "registry": chain.Registry}[name]
	if len(l.Topics) == 0 {
		return Ev{}, false
	}
	ev, err := c.ABI.EventByID(l.Topics[0])
	if err != nil {
		return Ev{}, false
	}
	raw := obj{}
	var indexed abi.Arguments
	for _, a := range ev.Inputs {
		if a.Indexed {
			indexed = append(indexed, a)
		}
	}
	if ev.Inputs.NonIndexed().UnpackIntoMap(raw, l.Data) != nil || abi.ParseTopicsIntoMap(raw, indexed, l.Topics[1:]) != nil {
		return Ev{}, false
	}
	e := Ev{Type: ev.Name, Contract: name, Block: l.BlockNumber, Tx: l.TxHash.Hex(), Args: obj{}}
	for _, a := range ev.Inputs {
		e.Args[a.Name] = plain(a.Type, raw[a.Name])
	}
	id, ok := raw["taskId"].(*big.Int)
	if !ok && name == "escrow" {
		id, ok = raw["id"].(*big.Int)
	}
	if ok {
		n := id.Int64()
		e.TaskID = &n
	}
	return e, true
}

func index(from *uint64) error {
	ctx := context.Background()
	to, err := chain.Client.BlockNumber(ctx)
	if err != nil || to < *from {
		return err
	}
	to = min(to, *from+9) // Alchemy free tier: 10-block getLogs
	logs, err := chain.Client.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(*from), ToBlock: new(big.Int).SetUint64(to),
		Addresses: []common.Address{chain.Escrow.Addr, chain.Staking.Addr, chain.Registry.Addr},
	})
	if err != nil {
		return err
	}
	mtx, err := broadcasts(ctx, *from, to)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	metaTxs = append(metaTxs, mtx...)
	for _, l := range logs {
		if e, ok := decode(l); ok {
			events = append(events, e)
			for ch := range subs {
				select {
				case ch <- e:
				default: // ponytail: slow SSE client drops events; per-client cursor if it matters
				}
			}
		}
	}
	*from = to + 1
	return nil
}

// Guard rejections revert and leave no logs, so find meta-txs by the broadcaster's nonce moving instead.
func broadcasts(ctx context.Context, from, to uint64) ([]obj, error) {
	if broadcaster == (common.Address{}) {
		return nil, nil
	}
	at := func(b uint64) *big.Int { return new(big.Int).SetUint64(b) }
	if bNonce == nil {
		n, err := chain.Client.NonceAt(ctx, broadcaster, at(from-1))
		if err != nil {
			return nil, err
		}
		bNonce = &n
	}
	n, err := chain.Client.NonceAt(ctx, broadcaster, at(to))
	if err != nil || n == *bNonce {
		return nil, err
	}
	out := []obj{}
	for b := from; b <= to; b++ {
		blk, err := chain.Client.BlockByNumber(ctx, at(b))
		if err != nil {
			return nil, err
		}
		for i, tx := range blk.Transactions() {
			if s, err := chain.Client.TransactionSender(ctx, tx, blk.Hash(), uint(i)); err != nil || s != broadcaster || tx.To() == nil {
				continue
			}
			r, err := chain.Client.TransactionReceipt(ctx, tx.Hash())
			if err != nil {
				return nil, err
			}
			row := obj{"tx": tx.Hash().Hex(), "block": b, "account": tx.To().Hex(), "ok": r.Status == 1, "input": hexutil.Encode(tx.Data())}
			if r.Status != 1 {
				// replay at parent state for the custom error data
				_, err := chain.Client.CallContract(ctx, ethereum.CallMsg{From: broadcaster, To: tx.To(), Gas: tx.Gas(), Data: tx.Data()}, at(b-1))
				var de rpc.DataError
				if errors.As(err, &de) {
					row["revert"] = de.ErrorData()
				}
			}
			out = append(out, row)
		}
	}
	*bNonce = n
	return out, nil
}

func snapshot() []Ev {
	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(events)
}

// unresolvable -> ""
func ensText(name, key string) string {
	v, _ := chain.EnsText(chain.Client, chain.Dep.UR, name, key)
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

var records = []string{"a2a", "skills", "role", "status", "version", "reputation", "token", "pool"}

func agentByID(id int64) obj {
	a := must(chain.Read[chain.Agent](chain.Registry, "agent", big.NewInt(id)))
	name := a.Label + ".agents." + chain.Parent
	recs := map[string]string{}
	for _, k := range records {
		recs[k] = ensText(name, k)
	}
	return obj{
		"id": id, "name": name, "label": a.Label, "owner": a.Owner.Hex(), "wallet": a.Wallet.Hex(), "runtime": a.Runtime.Hex(),
		"token": a.Token.Hex(), "poolId": hexutil.Encode(a.PoolId[:]), "reputation": a.Reputation,
		"usdc":         must(chain.Read[*big.Int](chain.Usdc, "balanceOf", a.Wallet)).String(),
		"pendingTasks": must(chain.Read[*big.Int](chain.Escrow, "pending", big.NewInt(id))).Int64(),
		"records":      recs, "bloxchain": bloxOf(a.Wallet),
	}
}

func agents() []obj {
	n := must(chain.Read[*big.Int](chain.Registry, "agentCount")).Int64()
	out := []obj{}
	for i := int64(1); i <= n; i++ {
		out = append(out, agentByID(i))
	}
	return out
}

func resolvers() []obj {
	evs := snapshot()
	out := []obj{}
	for _, e := range evs {
		if e.Type != "ResolverRegistered" {
			continue
		}
		w := e.Args["wallet"].(string)
		slashed := []obj{}
		for _, x := range evs {
			if x.Type == "Slashed" && x.Args["resolver"] == w {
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

func orchTask(id int64) obj {
	r, err := http.Get(fmt.Sprintf("%s/tasks/%d", orch, id))
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	var o obj
	d := json.NewDecoder(r.Body)
	d.UseNumber()
	if r.StatusCode >= 300 || d.Decode(&o) != nil {
		return nil
	}
	return o
}

func or(o obj, k string, def any) any {
	if v := o[k]; v != nil {
		return v
	}
	return def
}

func ints[T uint8 | uint16 | int64](xs []T) []int64 {
	out := make([]int64, len(xs))
	for i, x := range xs {
		out[i] = int64(x)
	}
	return out
}

func task(id int64) obj {
	bid := big.NewInt(id)
	t := must(chain.GetTask(bid))
	o := orchTask(id)
	evs, approvals, settlement := []Ev{}, []obj{}, []obj{}
	for _, e := range snapshot() {
		if e.TaskID == nil || *e.TaskID != id {
			continue
		}
		evs = append(evs, e)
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
	mu.Lock()
	spec, ok := db.Specs[strconv.FormatInt(id, 10)]
	mu.Unlock()
	var specOut any = spec
	if !ok {
		specOut = or(o, "spec", nil)
	}
	ostages, _ := o["stages"].([]any)
	stages := []obj{}
	for i, aid := range t.Agents {
		var s obj
		if i < len(ostages) {
			s, _ = ostages[i].(obj)
		}
		st := obj{"index": i, "agentId": aid.Int64(), "resultHash": hexutil.Encode(t.Results[i][:]), "status": "pending"}
		if t.Results[i] != ([32]byte{}) {
			st["status"] = "submitted"
		}
		// absent keys stay absent, like JSON.stringify dropping undefined
		for from, to := range map[string]string{"agent": "agent", "title": "title", "instructions": "instructions", "result": "output", "rationale": "rationale"} {
			if v, ok := s[from]; ok {
				st[to] = v
			}
		}
		if v := s["score"]; v != nil {
			st["score"] = v
		} else if i < len(t.Scores) {
			st["score"] = t.Scores[i]
		}
		stages = append(stages, st)
	}
	agentIDs := []int64{}
	for _, a := range t.Agents {
		agentIDs = append(agentIDs, a.Int64())
	}
	return obj{
		"id": id, "state": chain.TaskStates[t.State], "creator": t.Creator.Hex(), "bounty": t.Bounty.String(),
		"specHash": hexutil.Encode(t.Spec[:]), "planHash": hexutil.Encode(t.Plan[:]), "deadline": t.Deadline,
		"spec": specOut, "agents": agentIDs, "stages": stages, "scores": ints(t.Scores), "proposedSplit": or(o, "split", nil),
		"split": ints(t.Split), "approvals": approvals, "dispute": dispute, "settlement": settlement,
		"orchestratorTxs": or(o, "txs", obj{}), "events": evs,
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

func run(r *http.Request) (int, any) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 404, notFound
	}
	var body struct {
		Spec string `json:"spec"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	key := strconv.FormatInt(id, 10)
	if body.Spec != "" {
		t := must(chain.GetTask(big.NewInt(id)))
		if crypto.Keccak256Hash([]byte(body.Spec)) != t.Spec {
			return 400, obj{"error": "spec does not match onchain hash"}
		}
		mu.Lock()
		db.Specs[key] = body.Spec
		b := must(json.Marshal(db))
		mu.Unlock()
		must(0, os.MkdirAll(filepath.Dir(dbPath), 0o755))
		must(0, os.WriteFile(dbPath, b, 0o644))
	}
	mu.Lock()
	spec := db.Specs[key]
	mu.Unlock()
	req := must(json.Marshal(struct {
		TaskID int64  `json:"taskId"`
		Spec   string `json:"spec,omitempty"`
	}{id, spec}))
	res := must(http.Post(orch+"/run", "application/json", bytes.NewReader(req)))
	defer res.Body.Close()
	var out json.RawMessage
	must(0, json.NewDecoder(res.Body).Decode(&out))
	return res.StatusCode, out
}

func sse(w http.ResponseWriter, r *http.Request) {
	ch := make(chan Ev, 1024)
	mu.Lock()
	var replay []Ev
	if r.URL.Query().Has("replay") {
		replay = slices.Clone(events)
	}
	subs[ch] = true
	mu.Unlock()
	defer func() { mu.Lock(); delete(subs, ch); mu.Unlock() }()

	h := w.Header()
	h.Set("content-type", "text/event-stream")
	h.Set("cache-control", "no-cache")
	h.Set("access-control-allow-origin", "*")
	rc := http.NewResponseController(w)
	send := func(e Ev) { fmt.Fprintf(w, "data: %s\n\n", must(json.Marshal(e))) }
	w.WriteHeader(200)
	for _, e := range replay {
		send(e)
	}
	rc.Flush()
	for {
		select {
		case e := <-ch:
			send(e)
			rc.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func main() {
	chain.Init()
	dbPath = chain.Env("DB_PATH", filepath.Join(chain.Root, ".data", "api.json"))
	accounts = chain.Env("ACCOUNTS_FILE", filepath.Join(chain.Root, "contracts", "deployments", "anvil.accounts.json"))
	if b, err := os.ReadFile(dbPath); err == nil {
		must(0, json.Unmarshal(b, &db))
	}
	var acc struct{ Relayer common.Address }
	if b, err := os.ReadFile(accounts); err == nil {
		json.Unmarshal(b, &acc)
	}
	broadcaster = acc.Relayer
	names[chain.Escrow.Addr], names[chain.Staking.Addr], names[chain.Registry.Addr] = "escrow", "staking", "registry"

	go func() {
		from := chain.Dep.StartBlock
		for {
			if err := index(&from); err != nil {
				chain.Log("api", "index", err.Error())
			}
			time.Sleep(time.Second)
		}
	}()

	mux := http.NewServeMux()
	route(mux, "GET /health", func(*http.Request) (int, any) {
		mu.Lock()
		defer mu.Unlock()
		return 200, obj{"ok": true, "events": len(events)}
	})
	route(mux, "GET /agents", func(*http.Request) (int, any) { return 200, agents() })
	route(mux, "GET /agents/{name}", func(r *http.Request) (int, any) {
		p := r.PathValue("name")
		label := strings.Split(p, ".")[0]
		id, err := strconv.ParseInt(p, 10, 64)
		for _, a := range agents() {
			if a["label"] == label || (err == nil && a["id"] == id) {
				return 200, a
			}
		}
		return 404, notFound
	})
	route(mux, "GET /accounts/{addr}/metatx", func(r *http.Request) (int, any) {
		mu.Lock()
		defer mu.Unlock()
		out := []obj{}
		for _, m := range metaTxs {
			if strings.EqualFold(m["account"].(string), r.PathValue("addr")) {
				out = append(out, m)
			}
		}
		return 200, out
	})
	route(mux, "GET /resolvers", func(*http.Request) (int, any) { return 200, resolvers() })
	route(mux, "GET /tasks", func(*http.Request) (int, any) {
		out := []obj{}
		for i, n := int64(1), taskCount(); i <= n; i++ {
			out = append(out, task(i))
		}
		return 200, out
	})
	route(mux, "GET /tasks/{id}", func(r *http.Request) (int, any) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 || id > taskCount() {
			return 404, notFound
		}
		return 200, task(id)
	})
	route(mux, "POST /tasks/{id}/run", run)
	route(mux, "/", func(*http.Request) (int, any) { return 404, notFound })
	mux.HandleFunc("GET /events", sse)

	port := chain.Env("API_PORT", "8080")
	chain.Log("api", fmt.Sprintf(":%s orchestrator %s", port, orch))
	panic(http.ListenAndServe(":"+port, mux))
}
