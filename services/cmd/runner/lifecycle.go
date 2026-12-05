package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"

	"paycall/services/chain"
)

var (
	sb       Sandbox
	poll     = 5 * time.Second
	deadline = 15 * time.Minute
	locks    sync.Map // session id -> *sync.Mutex: provision and stop never overlap
)

func lock(id int64) func() {
	m, _ := locks.LoadOrStore(id, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

func serviceName(id int64) string { return fmt.Sprintf("%s%d", servicePrefix, id) }

func gatewayURL(id int64) string { return fmt.Sprintf("%s/sessions/%d/a2a", publicURL, id) }

func status(ctx context.Context, id int64) string {
	var s string
	pool.QueryRow(ctx, `select status from sessions where id = $1`, id).Scan(&s)
	return s
}

func fail(ctx context.Context, id int64, err error) {
	chain.Log("runner", "session", id, "failed:", err)
	pool.Exec(ctx, `update sessions set status = 'failed', error = $2 where id = $1 and status = 'provisioning'`, id, err.Error())
	// keep billing honest: a failed sandbox is torn down and closed like a stop
	if status(ctx, id) == "failed" {
		go stop(context.Background(), id, "failed")
	}
}

var errAborted = errors.New("session left provisioning")

func waitFor(ctx context.Context, id int64, name string, want ...string) (string, error) {
	end := time.Now().Add(deadline)
	for time.Now().Before(end) {
		if status(ctx, id) != "provisioning" {
			return "", errAborted
		}
		st, url, err := sb.Get(ctx, name)
		if err != nil {
			return "", err
		}
		if st == "FAILED" {
			return "", errors.New("lightsail deployment failed (image pull or health check " + cardPath + ")")
		}
		for _, w := range want {
			if st == w {
				return url, nil
			}
		}
		time.Sleep(poll)
	}
	return "", fmt.Errorf("%s not %v after %s", name, want, deadline)
}

type peer struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// [{name, url, token}]: the sandbox calls peers through the gateway with its own session token
func peersJSON(self int64, peers []peer) string {
	out := []map[string]string{}
	for _, p := range peers {
		out = append(out, map[string]string{"name": p.Name, "url": gatewayURL(p.ID), "token": sessionToken(self)})
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// Idempotent: resumes from whatever state the service is in (reconcile re-runs it after a restart).
func provision(ctx context.Context, id int64) {
	defer lock(id)()
	if status(ctx, id) != "provisioning" {
		return
	}
	t0 := time.Now()
	url, err := provisionSteps(ctx, id)
	if errors.Is(err, errAborted) {
		return
	}
	if err != nil {
		fail(ctx, id, err)
		return
	}
	pool.Exec(ctx, `update sessions set status = 'running', url = $2, started_at = now(), error = null where id = $1 and status = 'provisioning'`, id, url)
	chain.Log("runner", "session", id, "running", url, "ready in", time.Since(t0).Round(time.Second))
}

func provisionSteps(ctx context.Context, id int64) (string, error) {
	var image string
	var hirerKeys []string
	var devEnc, hirerEnc []byte
	var peers []peer
	err := pool.QueryRow(ctx, `select h.image, h.hirer_env_keys, h.dev_env_enc, e.env_enc,
		(select coalesce(json_agg(json_build_object('id', p.id, 'name', coalesce(a.label, 'agent-' || p.agent_id)) order by p.id), '[]')
		 from sessions p left join agents a on a.id = p.agent_id where p.id = any(s.peers))
		from sessions s join hosted_agents h on h.agent_id = s.agent_id left join session_env e on e.session_id = s.id
		where s.id = $1`, id).Scan(&image, &hirerKeys, &devEnc, &hirerEnc, &peers)
	if err != nil {
		return "", err
	}
	dev, err := unseal(devEnc)
	if err != nil {
		return "", fmt.Errorf("dev env: %w", err)
	}
	hirer, err := unseal(hirerEnc)
	if err != nil {
		return "", fmt.Errorf("hirer env: %w", err)
	}
	env, err := mergeEnv(dev, hirer, hirerKeys, map[string]string{
		"PAYCALL_SESSION_TOKEN": sessionToken(id),
		"PAYCALL_PEERS":         peersJSON(id, peers),
		"PAYCALL_SESSION_ID":    fmt.Sprint(id),
	})
	if err != nil {
		return "", err
	}

	name := serviceName(id)
	st, url, err := sb.Get(ctx, name)
	if err != nil {
		return "", err
	}
	if st == "RUNNING" && url != "" {
		return url, nil
	}
	if st == "" {
		if err := sb.Create(ctx, name); err != nil {
			return "", err
		}
	}
	if _, err := waitFor(ctx, id, name, "READY", "RUNNING"); err != nil {
		return "", err
	}
	ref, err := sb.Image(ctx, name, image)
	if err != nil {
		return "", err
	}
	if err := sb.Deploy(ctx, name, ref, env); err != nil {
		return "", err
	}
	// the deployment flips READY -> DEPLOYING asynchronously; give it a beat before waiting for RUNNING
	time.Sleep(poll)
	return waitFor(ctx, id, name, "RUNNING")
}

// Deletes the sandbox, closes billing (final charge + refund) and wipes the hirer env.
// Errors leave the session in 'stopping'; the tick loop retries.
func stop(ctx context.Context, id int64, final string) {
	defer lock(id)()
	if err := sb.Delete(ctx, serviceName(id)); err != nil {
		chain.Log("runner", "session", id, "delete:", err)
		return
	}
	charged := ""
	if billing != nil {
		if err := billingClose(id); err != nil {
			chain.Log("runner", "session", id, "Billing.close:", err)
			return
		}
		if s, err := onchainSession(id); err == nil {
			charged = s.Charged.String()
		}
	}
	pool.Exec(ctx, `delete from session_env where session_id = $1`, id)
	pool.Exec(ctx, `update sessions set status = $2, stopped_at = now(), charged = coalesce(nullif($3, '')::numeric, charged)
		where id = $1 and status in ('stopping', 'failed')`, id, final, charged)
	chain.Log("runner", "session", id, final)
}

// Request a stop; returns false if the session is not live.
func requestStop(ctx context.Context, id int64) bool {
	tag, _ := pool.Exec(ctx, `update sessions set status = 'stopping' where id = $1 and status in ('provisioning', 'running')`, id)
	if tag.RowsAffected() == 0 {
		return false
	}
	go stop(context.Background(), id, "closed")
	return true
}

type live struct {
	id     int64
	status string
}

// Deletes paycall-s* services with no live session; returns sessions to resume and to stop.
func reconcile(ctx context.Context, sb Sandbox, sessions []live) (resume, halt []int64, err error) {
	names, err := sb.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	have, keep := map[string]bool{}, map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, s := range sessions {
		keep[serviceName(s.id)] = true
		switch {
		case s.status == "provisioning":
			resume = append(resume, s.id)
		case s.status == "stopping", s.status == "running" && !have[serviceName(s.id)]:
			halt = append(halt, s.id)
		}
	}
	for _, n := range names {
		if !keep[n] {
			chain.Log("runner", "deleting orphan", n)
			if err := sb.Delete(ctx, n); err != nil {
				return nil, nil, err
			}
		}
	}
	return resume, halt, nil
}

func liveSessions(ctx context.Context, where string) []live {
	rows, _ := pool.Query(ctx, `select id, status from sessions where `+where)
	defer rows.Close()
	out := []live{}
	for rows.Next() {
		var l live
		rows.Scan(&l.id, &l.status)
		out = append(out, l)
	}
	return out
}

func startup(ctx context.Context) error {
	resume, halt, err := reconcile(ctx, sb, liveSessions(ctx, `status in ('provisioning', 'running', 'stopping')`))
	if err != nil {
		return err
	}
	for _, id := range resume {
		go provision(context.Background(), id)
	}
	for _, id := range halt {
		pool.Exec(ctx, `update sessions set status = 'stopping' where id = $1`, id)
		go stop(context.Background(), id, "closed")
	}
	return nil
}

// Subset of Billing.sol (feat/hosted-contracts); inline so the runner needs no contracts/out.
const billingABI = `[
{"name":"charge","type":"function","stateMutability":"nonpayable","inputs":[{"name":"sessionId","type":"uint256"}],"outputs":[]},
{"name":"close","type":"function","stateMutability":"nonpayable","inputs":[{"name":"sessionId","type":"uint256"}],"outputs":[]},
{"name":"open","type":"function","stateMutability":"nonpayable","inputs":[{"name":"agentId","type":"uint256"},{"name":"maxHours","type":"uint32"}],"outputs":[{"type":"uint256"}]},
{"name":"getSession","type":"function","stateMutability":"view","inputs":[{"name":"sessionId","type":"uint256"}],"outputs":[{"type":"tuple","components":[
 {"name":"hirer","type":"address"},{"name":"start","type":"uint64"},{"name":"maxHours","type":"uint32"},{"name":"closed","type":"bool"},
 {"name":"agentId","type":"uint256"},{"name":"price","type":"uint256"},{"name":"escrowed","type":"uint256"},{"name":"charged","type":"uint256"}]}]},
{"name":"pricePerHour","type":"function","stateMutability":"view","inputs":[{"type":"uint256"}],"outputs":[{"type":"uint256"}]},
{"name":"agent","type":"function","stateMutability":"view","inputs":[{"type":"uint256"}],"outputs":[{"type":"tuple","components":[
 {"name":"owner","type":"address"},{"name":"wallet","type":"address"},{"name":"runtime","type":"address"},{"name":"token","type":"address"},
 {"name":"poolId","type":"bytes32"},{"name":"node","type":"bytes32"},{"name":"reputation","type":"uint8"},{"name":"label","type":"string"}]}]}]`

// field order = Billing.Session
type OnSession struct {
	Hirer    common.Address
	Start    uint64
	MaxHours uint32
	Closed   bool
	AgentId  *big.Int
	Price    *big.Int
	Escrowed *big.Int
	Charged  *big.Int
}

var (
	billing   *chain.Contract // nil: no Billing in deployments json, sessions are trusted from the authed hirer (dev)
	registry  chain.Contract
	billerKey string
)

func initChain(registryAddr, billingAddr common.Address) {
	a, err := abi.JSON(strings.NewReader(billingABI))
	if err != nil {
		panic(err)
	}
	registry = chain.Contract{Addr: registryAddr, ABI: a}
	if billingAddr == (common.Address{}) {
		chain.Log("runner", "WARN: no `billing` in deployments json: sessions not checked or charged onchain")
		return
	}
	billing = &chain.Contract{Addr: billingAddr, ABI: a}
}

func onchainSession(id int64) (OnSession, error) {
	return chain.Read[OnSession](*billing, "getSession", big.NewInt(id))
}

func billingClose(id int64) error {
	s, err := onchainSession(id)
	if err != nil || s.Closed {
		return err
	}
	_, err = chain.Send(billerKey, *billing, "close", big.NewInt(id))
	return err
}

// Charges running sessions, stops exhausted/closed ones, retries stuck stops.
func billingTick(ctx context.Context) {
	for _, s := range liveSessions(ctx, `status in ('running', 'stopping')`) {
		if s.status == "stopping" {
			go stop(context.Background(), s.id, "closed")
			continue
		}
		if billing == nil {
			continue
		}
		if _, err := chain.Send(billerKey, *billing, "charge", big.NewInt(s.id)); err != nil {
			chain.Log("runner", "session", s.id, "Billing.charge:", err)
		}
		on, err := onchainSession(s.id)
		if err != nil {
			chain.Log("runner", "session", s.id, "getSession:", err)
			continue
		}
		pool.Exec(ctx, `update sessions set charged = $2 where id = $1`, s.id, on.Charged.String())
		if on.Closed || on.Charged.Cmp(on.Escrowed) >= 0 {
			chain.Log("runner", "session", s.id, "escrow exhausted or closed: stopping")
			requestStop(ctx, s.id)
		}
	}
}
