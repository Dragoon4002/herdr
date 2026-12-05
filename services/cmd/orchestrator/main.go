// run from repo root: contracts/ and .data/ are cwd-relative
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"math"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

var TASK_STATES = []string{"None", "Funded", "Planned", "InProgress", "Delivered", "SplitProposed", "Settled", "Disputed", "Resolved"}

type Stage struct {
	Agent        string  `json:"agent"`
	Title        string  `json:"title"`
	Instructions string  `json:"instructions"`
	Result       *string `json:"result,omitempty"`
	Score        *int    `json:"score,omitempty"`
	Rationale    *string `json:"rationale,omitempty"`
}

type Task struct {
	TaskID   int               `json:"taskId"`
	Spec     string            `json:"spec"`
	PlanHash string            `json:"planHash,omitempty"`
	Stages   []*Stage          `json:"stages"`
	Split    []int             `json:"split,omitempty"`
	Txs      map[string]string `json:"txs"`
	Status   string            `json:"status"` // planning|planned|in_progress|judging|split_proposed|failed
	Error    string            `json:"error,omitempty"`
}

// caller holds mu
func setStatus(t *Task, s string, err error) {
	t.Status, t.Error = s, ""
	if err != nil {
		t.Status, t.Error = "failed", err.Error()
	}
	save()
}

// status from filled fields: state files predating Status, and after concurrent judges
func deriveStatus(t *Task) string {
	if len(t.Stages) == 0 {
		return "planning"
	}
	if t.Txs["proposeSplit"] != "" {
		return "split_proposed"
	}
	in := 0
	for _, s := range t.Stages {
		if s.Result != nil {
			in++
			if s.Score == nil {
				return "judging"
			}
		}
	}
	if in == len(t.Stages) {
		return "judging" // all scored, split not proposed yet
	}
	return "in_progress"
}

type onTask struct {
	Creator   common.Address
	State     uint8
	Deadline  uint64
	Approvals uint32
	Bounty    *big.Int
	Spec      [32]byte
	Plan      [32]byte
	Agents    []*big.Int
	Results   [][32]byte
	Scores    []uint8
	Split     []uint16
}

type onAgent struct {
	Owner, Wallet, Runtime, Token common.Address
	PoolId, Node                  [32]byte
	Reputation                    uint8
	Label                         string
}

var (
	ctx      = context.Background()
	env      = os.Getenv
	client   *ethclient.Client
	key      *ecdsa.PrivateKey
	chainID  *big.Int
	escrow   *bind.BoundContract
	registry *bind.BoundContract
	ensReg   *bind.BoundContract
	resABI   = mustABI(`[{"type":"function","name":"text","stateMutability":"view","inputs":[{"type":"bytes32"},{"type":"string"}],"outputs":[{"type":"string"}]}]`)
	parent   string
	cardURL  string
	stateF   = or(env("ORCH_STATE"), ".data/orchestrator.json")

	mu    sync.Mutex // guards tasks + state file
	tasks = map[int]*Task{}
	txMu  sync.Mutex // one key -> serialize nonces
)

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func mustABI(j string) abi.ABI {
	a, err := abi.JSON(strings.NewReader(j))
	if err != nil {
		panic(err)
	}
	return a
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func logf(format string, a ...any) {
	fmt.Printf("[%s orch] %s\n", time.Now().UTC().Format("15:04:05"), fmt.Sprintf(format, a...))
}

// JSON.stringify parity: no HTML escaping, no trailing newline.
func jsonJS(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

func hash(s string) string { return crypto.Keccak256Hash([]byte(s)).Hex() }

func save() {
	_ = os.MkdirAll(filepath.Dir(stateF), 0o755)
	b, _ := json.MarshalIndent(tasks, "", " ")
	if err := os.WriteFile(stateF, b, 0o644); err != nil {
		logf("save failed %v", err)
	}
}

// dust to last; all-zero -> even
func bps(v []int) []int {
	n, s := len(v), 0
	x := make([]int, n)
	for i, y := range v {
		x[i] = max(0, y)
		s += x[i]
	}
	out, sum := make([]int, n), 0
	for i := range x {
		if s > 0 {
			out[i] = x[i] * 10_000 / s
		} else {
			out[i] = 10_000 / n
		}
		sum += out[i]
	}
	out[n-1] += 10_000 - sum
	return out
}

func clampScore(f float64) int { return max(0, min(100, int(math.Floor(f+0.5)))) }

func contract(addr, name string) *bind.BoundContract {
	var art struct{ ABI json.RawMessage }
	must(0, json.Unmarshal(must(os.ReadFile(fmt.Sprintf("contracts/out/%s.sol/%s.json", name, name))), &art))
	a := mustABI(string(art.ABI))
	return bind.NewBoundContract(common.HexToAddress(addr), a, client, client, client)
}

func call[T any](c *bind.BoundContract, method string, args ...any) (T, error) {
	var out []any
	var zero T
	if err := c.Call(&bind.CallOpts{Context: ctx}, &out, method, args...); err != nil {
		return zero, err
	}
	return *abi.ConvertType(out[0], new(T)).(*T), nil
}

func send(c *bind.BoundContract, method string, args ...any) (string, error) {
	txMu.Lock()
	defer txMu.Unlock()
	auth := bind.NewKeyedTransactor(key, chainID)
	auth.Context = ctx
	tx, err := c.Transact(auth, method, args...)
	if err != nil {
		return "", err
	}
	r, err := bind.WaitMined(ctx, client, tx.Hash())
	if err != nil {
		return "", err
	}
	if r.Status != 1 {
		return "", fmt.Errorf("%s reverted %s", method, tx.Hash().Hex())
	}
	return tx.Hash().Hex(), nil
}

func getTask(id int) (onTask, error) { return call[onTask](escrow, "getTask", big.NewInt(int64(id))) }

func namehash(name string) [32]byte {
	var node [32]byte
	if name == "" {
		return node
	}
	labels := strings.Split(name, ".")
	for i := len(labels) - 1; i >= 0; i-- {
		node = crypto.Keccak256Hash(node[:], crypto.Keccak256([]byte(labels[i])))
	}
	return node
}

func ensText(name, k string) (string, error) {
	node := namehash(name)
	r, err := call[common.Address](ensReg, "resolver", node)
	if err != nil || r == (common.Address{}) {
		return "", err
	}
	return call[string](bind.NewBoundContract(r, resABI, client, client, client), "text", node, k)
}

func agentName(label string) string { return label + ".agents." + parent }

func dataPart(v any) *a2a.Part {
	return &a2a.Part{Content: a2a.Data{Value: v}, MediaType: "application/json"}
}

func a2aSend(url string, data any) error {
	card, err := agentcard.DefaultResolver.Resolve(ctx, url)
	if err != nil {
		return err
	}
	c, err := a2aclient.NewFromCard(ctx, card)
	if err != nil {
		return err
	}
	_, err = c.SendMessage(ctx, &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, dataPart(data))})
	return err
}

func a2aName(name string, data any) error {
	url, err := ensText(name, "a2a")
	if err != nil {
		return err
	}
	if url == "" {
		return fmt.Errorf("no a2a record for %s", name)
	}
	return a2aSend(url, data)
}

func kick(t *Task) {
	go func() {
		if err := a2aName(t.Stages[0].Agent, map[string]any{"type": "task_ready", "taskId": t.TaskID}); err != nil {
			logf("kick failed %v", err)
		}
	}()
}

type a2aReq struct {
	Type   string `json:"type"`
	TaskID int    `json:"taskId"`
	Agent  string `json:"agent"`
	Stage  int    `json:"stage"`
	Result string `json:"result"`
}

// snapshot under lock: judge goroutine mutates stages concurrently.
func snapshot(v any) json.RawMessage {
	mu.Lock()
	defer mu.Unlock()
	return jsonJS(v)
}

func onA2A(raw any) (any, error) {
	var d a2aReq
	if err := json.Unmarshal(jsonJS(raw), &d); err != nil {
		return nil, err
	}
	mu.Lock()
	task := tasks[d.TaskID]
	mu.Unlock()
	if task == nil {
		return nil, fmt.Errorf("unknown task %d", d.TaskID)
	}
	switch d.Type {
	case "get_assignment":
		for i, s := range task.Stages {
			if s.Agent == d.Agent {
				var next *string
				if i+1 < len(task.Stages) {
					next = &task.Stages[i+1].Agent
				}
				return map[string]any{"taskId": task.TaskID, "stage": i, "spec": task.Spec, "title": s.Title, "instructions": s.Instructions, "next": next}, nil
			}
		}
		return nil, fmt.Errorf("%s not on task %d", d.Agent, d.TaskID)
	case "submit":
		t, err := getTask(task.TaskID)
		if err != nil {
			return nil, err
		}
		if d.Stage < 0 || d.Stage >= len(task.Stages) || d.Stage >= len(t.Results) || common.Hash(t.Results[d.Stage]).Hex() != hash(d.Result) {
			return nil, errors.New("result hash not submitted onchain")
		}
		mu.Lock()
		s := task.Stages[d.Stage]
		s.Result = &d.Result
		setStatus(task, "judging", nil)
		mu.Unlock()
		logf("task %d stage %d received from %s", task.TaskID, d.Stage, s.Agent)
		go score(task, d.Stage)
		return map[string]any{"ok": true}, nil
	case "get_evidence":
		t, err := getTask(task.TaskID)
		if err != nil {
			return nil, err
		}
		results := make([]string, len(t.Results))
		for i, r := range t.Results {
			results[i] = common.Hash(r).Hex()
		}
		return snapshot(struct {
			*Task
			Onchain any `json:"onchain"`
		}{task, map[string]any{"state": TASK_STATES[t.State], "results": results, "split": t.Split}}), nil
	}
	return nil, fmt.Errorf("unknown type %s", d.Type)
}

// i < 0: propose only
func score(task *Task, i int) {
	var err error
	if i >= 0 {
		err = judge(task, i)
	}
	if err == nil {
		err = maybePropose(task)
	}
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		logf("task %d judge/propose failed %v", task.TaskID, err)
	}
	setStatus(task, deriveStatus(task), err)
}

func maybePropose(task *Task) error {
	mu.Lock()
	scores := make([]uint8, len(task.Stages))
	w := make([]int, len(task.Stages))
	for i, s := range task.Stages {
		if s.Score == nil {
			mu.Unlock()
			return nil
		}
		scores[i], w[i] = uint8(*s.Score), *s.Score
	}
	if task.Split != nil {
		mu.Unlock()
		return nil
	}
	mu.Unlock()
	t, err := getTask(task.TaskID)
	if err != nil || TASK_STATES[t.State] != "Delivered" {
		return err
	}
	mu.Lock()
	if task.Split != nil { // lost the race to a concurrent judge
		mu.Unlock()
		return nil
	}
	task.Split = bps(w)
	split := make([]uint16, len(task.Split))
	for i, v := range task.Split {
		split[i] = uint16(v)
	}
	save() // claim before tx so concurrent submits don't double-propose
	mu.Unlock()
	h, err := send(escrow, "proposeSplit", big.NewInt(int64(task.TaskID)), scores, split)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		task.Split = nil // release claim so next submit/retry can propose
		save()
		return err
	}
	task.Txs["proposeSplit"] = h
	save()
	logf("task %d split proposed %v", task.TaskID, task.Split)
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(jsonJS(v))
}

func run(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TaskID any     `json:"taskId"`
		Spec   *string `json:"spec"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&body)
	id, _ := strconv.Atoi(fmt.Sprint(body.TaskID))
	mu.Lock()
	t := tasks[id]
	mu.Unlock()
	if t != nil && len(t.Stages) > 0 {
		writeJSON(w, 200, snapshot(t))
		kick(t) // re-kick is idempotent (agents dedupe per task)
		return
	}
	if body.Spec == nil || *body.Spec == "" {
		writeJSON(w, 400, map[string]string{"error": "spec text required"})
		return
	}
	t, err := start(id, *body.Spec)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, snapshot(t))
}

func start(id int, spec string) (*Task, error) {
	t, err := plan(id, spec)
	mu.Lock()
	defer mu.Unlock()
	if err != nil {
		if p := tasks[id]; p != nil && len(p.Stages) == 0 {
			setStatus(p, "", err)
		}
		return nil, err
	}
	setStatus(t, "in_progress", nil)
	logf("task %d planned %s; kicking %s", id, t.PlanHash, t.Stages[0].Agent)
	kick(t)
	return t, nil
}

// pick up where a previous run stopped; onchain state is the source of truth
func resume() {
	mu.Lock()
	var todo []*Task
	for _, t := range tasks {
		if t.Status != "split_proposed" {
			todo = append(todo, t)
		}
	}
	mu.Unlock()
	for _, t := range todo {
		on, err := getTask(t.TaskID)
		if err != nil {
			logf("resume task %d: %v", t.TaskID, err)
			continue
		}
		mu.Lock()
		if on.State >= 5 { // SplitProposed or later: nothing left for us
			setStatus(t, "split_proposed", nil)
			mu.Unlock()
			continue
		}
		if t.Split != nil && t.Txs["proposeSplit"] == "" {
			t.Split = nil // crashed holding the propose claim; tx never landed (state < SplitProposed)
		}
		st, spec, n := t.Status, t.Spec, len(t.Stages)
		var unscored []int
		all := n > 0
		for i, s := range t.Stages {
			if s.Result == nil {
				all = false
			} else if s.Score == nil {
				unscored = append(unscored, i)
			}
		}
		mu.Unlock()
		logf("resume task %d (%s, onchain %s)", t.TaskID, st, TASK_STATES[on.State])
		switch {
		case n == 0:
			if _, err := start(t.TaskID, spec); err != nil {
				logf("resume plan task %d: %v", t.TaskID, err)
			}
		case st == "planned":
			mu.Lock()
			setStatus(t, "in_progress", nil)
			mu.Unlock()
			kick(t)
		case len(unscored) > 0 || all:
			for _, i := range unscored {
				score(t, i)
			}
			if len(unscored) == 0 {
				score(t, -1)
			}
		}
		// in_progress: agents pull assignments over A2A
	}
}

func main() {
	var dep struct {
		ChainID     int64  `json:"chainId"`
		EnsParent   string `json:"ensParent"`
		EnsRegistry string `json:"ensRegistry"`
		Escrow      string `json:"escrow"`
		Registry    string `json:"registry"`
	}
	must(0, json.Unmarshal(must(os.ReadFile(or(env("DEPLOYMENTS"), "contracts/deployments/anvil.json"))), &dep))
	client = must(ethclient.Dial(or(env("RPC_URL"), "http://127.0.0.1:8545")))
	chainID = big.NewInt(dep.ChainID)
	if c := env("CHAIN_ID"); c != "" {
		chainID = big.NewInt(int64(must(strconv.Atoi(c))))
	}
	// default = anvil mnemonic account 0; must equal escrow.orchestrator
	key = must(crypto.HexToECDSA(strings.TrimPrefix(or(env("ORCHESTRATOR_KEY"), or(env("DEPLOYER_KEY"), "0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")), "0x")))
	escrow = contract(dep.Escrow, "TaskEscrow")
	registry = contract(dep.Registry, "AgentRegistry")
	ensReg = bind.NewBoundContract(common.HexToAddress(dep.EnsRegistry), mustABI(`[{"type":"function","name":"resolver","stateMutability":"view","inputs":[{"type":"bytes32"}],"outputs":[{"type":"address"}]}]`), client, client, client)
	parent = or(env("ENS_PARENT_NAME"), or(dep.EnsParent, "paycall.eth"))
	initLLM()

	if b, err := os.ReadFile(stateF); err == nil {
		must(0, json.Unmarshal(b, &tasks))
		for _, t := range tasks {
			if t.Status == "" {
				t.Status = deriveStatus(t)
			}
		}
	}
	go resume()

	port := or(env("ORCHESTRATOR_PORT"), "8081")
	base := or(env("PUBLIC_HOST"), "http://127.0.0.1") + ":" + port
	cardURL = base + "/.well-known/agent-card.json"
	skill := func(s string) a2a.AgentSkill {
		return a2a.AgentSkill{ID: s, Name: s, Description: s, Tags: []string{s}}
	}
	card := &a2a.AgentCard{
		Name: "paycall-orchestrator", Description: "Plans tasks into stages, serves assignments, judges results", Version: "1",
		SupportedInterfaces: []*a2a.AgentInterface{{URL: base + "/a2a/jsonrpc", ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: "1.0"}},
		DefaultInputModes:   []string{"application/json"}, DefaultOutputModes: []string{"application/json"},
		Skills: []a2a.AgentSkill{skill("plan"), skill("assign"), skill("judge")},
	}
	exec := a2asrv.AgentExecutorFunc(func(_ context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			var in any = map[string]any{}
			for _, p := range ec.Message.Parts {
				if v := p.Data(); v != nil {
					in = v
					break
				}
			}
			out, err := onA2A(in)
			if err != nil {
				out = map[string]any{"ok": false, "error": err.Error()}
			}
			m := a2a.NewMessage(a2a.MessageRoleAgent, dataPart(out))
			m.ContextID = ec.ContextID
			yield(m, nil)
		}
	})

	mux := http.NewServeMux()
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	mux.Handle("/a2a/jsonrpc", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(exec)))
	mux.HandleFunc("POST /run", run)
	mux.HandleFunc("GET /tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		mu.Lock()
		t := tasks[id]
		mu.Unlock()
		if t == nil {
			writeJSON(w, 404, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, 200, snapshot(t))
	})
	mux.HandleFunc("GET /tasks", func(w http.ResponseWriter, r *http.Request) {
		st := r.URL.Query().Get("status")
		mu.Lock()
		out := []*Task{}
		for _, t := range tasks {
			if st == "" || t.Status == st {
				out = append(out, t)
			}
		}
		slices.SortFunc(out, func(a, b *Task) int { return a.TaskID - b.TaskID })
		b := jsonJS(out)
		mu.Unlock()
		w.Header().Set("content-type", "application/json; charset=utf-8")
		w.Write(b)
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) })

	logf("A2A on %s, orchestrator %s, task ENS task-<id>.tasks.%s", cardURL, crypto.PubkeyToAddress(key.PublicKey).Hex(), parent)
	panic(http.ListenAndServe(":"+port, mux))
}
