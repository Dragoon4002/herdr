// Runner: hosted-agent sandboxes on Lightsail, hirer env injection, A2A gateway, Billing ticks.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"paycall/services/chain"
	"paycall/services/db"
)

type obj = map[string]any

var (
	pool         *pgxpool.Pool
	publicURL    string
	maxSandboxes = 5
)

func writeJSON(w http.ResponseWriter, status int, b any) {
	w.Header().Set("content-type", "application/json")
	w.Header().Set("access-control-allow-origin", "*")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(b)
}

func errf(status int, format string, a ...any) (int, any) {
	return status, obj{"error": fmt.Sprintf(format, a...)}
}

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

func decode(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func bearerOf(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("authorization"), "Bearer "); ok {
		return t
	}
	return r.URL.Query().Get("token") // EventSource can't set headers
}

func caller(r *http.Request) (common.Address, bool) { return whoami(bearerOf(r)) }

const sessionCols = `id, agent_id, hirer, status, service_name, started_at, stopped_at, charged::text, error, peers, created_at`

func sessions(ctx context.Context, where string, args ...any) []obj {
	rows, _ := pool.Query(ctx, `select `+sessionCols+` from sessions where `+where+` order by id`, args...)
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (obj, error) {
		var id, agent int64
		var hirer, st, svc, charged string
		var started, stopped *time.Time
		var created time.Time
		var e *string
		var peers []int64
		err := r.Scan(&id, &agent, &hirer, &st, &svc, &started, &stopped, &charged, &e, &peers, &created)
		return obj{"id": id, "agentId": agent, "hirer": hirer, "status": st, "serviceName": svc,
			"gatewayUrl": gatewayURL(id), "cardUrl": gatewayURL(id) + cardPath, "peers": peers,
			"createdAt": created, "startedAt": started, "stoppedAt": stopped, "charged": charged, "error": e}, err
	})
	if err != nil {
		panic(err)
	}
	return out
}

// the session if it belongs to the caller
func ownSession(r *http.Request) (obj, int, any) {
	me, ok := caller(r)
	if !ok {
		s, b := errf(401, "bearer required: POST /auth")
		return nil, s, b
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	ss := sessions(r.Context(), "id = $1", id)
	if len(ss) == 0 {
		return nil, 404, obj{"error": "not found"}
	}
	if !strings.EqualFold(ss[0]["hirer"].(string), me.Hex()) {
		s, b := errf(403, "not your session")
		return nil, s, b
	}
	return ss[0], 0, nil
}

func registerHosted(r *http.Request) (int, any) {
	me, ok := caller(r)
	if !ok {
		return errf(401, "bearer required: POST /auth")
	}
	var b struct {
		AgentID      int64             `json:"agentId"`
		Image        string            `json:"image"`
		PricePerHour string            `json:"pricePerHour"`
		HirerEnvKeys []string          `json:"hirerEnvKeys"`
		DevEnv       map[string]string `json:"devEnv"`
	}
	if err := decode(r, &b); err != nil {
		return errf(400, "%v", err)
	}
	if b.Image == "" || b.AgentID < 1 {
		return errf(400, "agentId and image required")
	}
	if b.PricePerHour == "" {
		b.PricePerHour = "0"
	}
	if _, ok := new(big.Int).SetString(b.PricePerHour, 10); !ok {
		return errf(400, "pricePerHour: integer USDC units (6 dp)")
	}
	keys := map[string]bool{}
	for _, k := range b.HirerEnvKeys {
		keys[k] = true
	}
	if err := checkKeys(keys); err != nil {
		return errf(400, "hirerEnvKeys: %v", err)
	}
	if err := checkKeys(b.DevEnv); err != nil {
		return errf(400, "devEnv: %v", err)
	}
	a, err := chain.Read[chain.Agent](registry, "agent", big.NewInt(b.AgentID))
	if err != nil {
		return errf(502, "registry: %v", err)
	}
	if a.Owner != me {
		return errf(403, "agent %d is owned by %s", b.AgentID, a.Owner.Hex())
	}
	// onchain price is what Billing charges; the body value only counts on registries without pricePerHour
	if p, err := chain.Read[*big.Int](registry, "pricePerHour", big.NewInt(b.AgentID)); err == nil {
		b.PricePerHour = p.String()
	}
	if b.HirerEnvKeys == nil {
		b.HirerEnvKeys = []string{}
	}
	var enc []byte
	if b.DevEnv != nil {
		enc = seal(b.DevEnv)
	}
	// devEnv omitted on update keeps the stored one
	if _, err := pool.Exec(r.Context(), `insert into hosted_agents (agent_id, image, price_per_hour, hirer_env_keys, dev_env_enc)
		values ($1, $2, $3, $4, $5) on conflict (agent_id) do update set image = $2, price_per_hour = $3, hirer_env_keys = $4,
		dev_env_enc = coalesce($5, hosted_agents.dev_env_enc), updated_at = now()`,
		b.AgentID, b.Image, b.PricePerHour, b.HirerEnvKeys, enc); err != nil {
		panic(err)
	}
	return 200, obj{"agentId": b.AgentID, "image": b.Image, "pricePerHour": b.PricePerHour, "hirerEnvKeys": b.HirerEnvKeys, "devEnvKeys": len(b.DevEnv)}
}

func hostedAgents(r *http.Request) (int, any) {
	rows, _ := pool.Query(r.Context(), `select h.agent_id, h.image, h.price_per_hour::text, h.hirer_env_keys, a.name, a.label
		from hosted_agents h left join agents a on a.id = h.agent_id order by h.agent_id`)
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (obj, error) {
		var id int64
		var image, price string
		var keys []string
		var name, label *string
		err := r.Scan(&id, &image, &price, &keys, &name, &label)
		return obj{"agentId": id, "image": image, "pricePerHour": price, "hirerEnvKeys": keys, "name": name, "label": label}, err
	})
	if err != nil {
		panic(err)
	}
	return 200, out
}

type hireItem struct {
	SessionID int64             `json:"sessionId"`
	AgentID   int64             `json:"agentId"`
	Env       map[string]string `json:"env"`
}

func hire(r *http.Request) (int, any) {
	me, ok := caller(r)
	if !ok {
		return errf(401, "bearer required: POST /auth")
	}
	var b struct {
		Sessions []hireItem `json:"sessions"`
	}
	if err := decode(r, &b); err != nil || len(b.Sessions) == 0 {
		return errf(400, "body: {sessions: [{sessionId, agentId?, env?}]}")
	}
	ctx := r.Context()
	for i, it := range b.Sessions {
		if billing == nil {
			if it.AgentID < 1 {
				return errf(400, "sessions[%d]: agentId required (no Billing deployed)", i)
			}
			continue
		}
		on, err := onchainSession(it.SessionID)
		if err != nil {
			return errf(502, "Billing.getSession(%d): %v", it.SessionID, err)
		}
		if on.Hirer != me || on.Closed {
			return errf(403, "session %d: not an open session of %s", it.SessionID, me.Hex())
		}
		if it.AgentID != 0 && it.AgentID != on.AgentId.Int64() {
			return errf(400, "session %d is for agent %s", it.SessionID, on.AgentId)
		}
		b.Sessions[i].AgentID = on.AgentId.Int64()
	}
	ids := []int64{}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `select pg_advisory_xact_lock(7002), (select count(*) from sessions where status in ('provisioning', 'running', 'stopping'))`).Scan(nil, &n); err != nil {
			return err
		}
		if n+len(b.Sessions) > maxSandboxes {
			return httpErr{503, fmt.Sprintf("sandbox cap: %d live, max %d (PAYCALL_MAX_SANDBOXES)", n, maxSandboxes)}
		}
		for i, it := range b.Sessions {
			var keys []string
			if err := tx.QueryRow(ctx, `select hirer_env_keys from hosted_agents where agent_id = $1`, it.AgentID).Scan(&keys); err != nil {
				return httpErr{404, fmt.Sprintf("agent %d is not a hosted agent", it.AgentID)}
			}
			if _, err := mergeEnv(nil, it.Env, keys, nil); err != nil {
				return httpErr{400, fmt.Sprintf("agent %d: %v", it.AgentID, err)}
			}
			if billing == nil && it.SessionID == 0 {
				// rows are inserted after this loop, so max(id) alone would hand every item the same id
				tx.QueryRow(ctx, `select greatest(coalesce(max(id), 0), $1::bigint) + 1 from sessions`, slices.Max(append([]int64{0}, ids...))).Scan(&b.Sessions[i].SessionID)
			}
			ids = append(ids, b.Sessions[i].SessionID)
		}
		for _, it := range b.Sessions {
			peers := []int64{}
			for _, p := range ids {
				if p != it.SessionID {
					peers = append(peers, p)
				}
			}
			tag, err := tx.Exec(ctx, `insert into sessions (id, agent_id, hirer, status, service_name, token_hash, peers)
				values ($1, $2, $3, 'provisioning', $4, $5, $6) on conflict do nothing`,
				it.SessionID, it.AgentID, me.Hex(), serviceName(it.SessionID), tokenHash(sessionToken(it.SessionID)), peers)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpErr{409, fmt.Sprintf("session %d already exists", it.SessionID)}
			}
			if _, err := tx.Exec(ctx, `insert into session_env (session_id, env_enc) values ($1, $2)`, it.SessionID, seal(it.Env)); err != nil {
				return err
			}
		}
		return nil
	})
	if he, ok := errors.AsType[httpErr](err); ok {
		return errf(he.status, "%s", he.msg)
	}
	if err != nil {
		panic(err)
	}
	for _, id := range ids {
		go provision(context.Background(), id)
	}
	return 202, sessions(ctx, "id = any($1)", ids)
}

type httpErr struct {
	status int
	msg    string
}

func (e httpErr) Error() string { return e.msg }

func events(w http.ResponseWriter, r *http.Request) {
	s, code, body := ownSession(r)
	if s == nil {
		writeJSON(w, code, body)
		return
	}
	id := s["id"].(int64)
	w.Header().Set("content-type", "text/event-stream")
	w.Header().Set("cache-control", "no-cache")
	w.Header().Set("access-control-allow-origin", "*")
	rc := http.NewResponseController(w)
	last := ""
	// ponytail: polls Postgres every 2s per stream; LISTEN/NOTIFY if many concurrent viewers
	for {
		ss := sessions(r.Context(), "id = $1", id)
		if len(ss) == 0 {
			return
		}
		b, _ := json.Marshal(ss[0])
		if st := ss[0]["status"].(string); string(b) != last {
			fmt.Fprintf(w, "event: status\ndata: %s\n\n", b)
			rc.Flush()
			last = string(b)
			if st == "closed" || st == "failed" {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// Absolute card URLs point at the sandbox (or wherever the agent thinks it lives); clients must use the gateway.
func rewriteCard(body []byte, gw string) ([]byte, error) {
	var card map[string]any
	if err := json.Unmarshal(body, &card); err != nil {
		return nil, err
	}
	fix := func(m map[string]any) {
		if s, ok := m["url"].(string); ok {
			if u, err := url.Parse(s); err == nil {
				m["url"] = gw + u.Path
			}
		}
	}
	fix(card)
	for _, k := range []string{"supportedInterfaces", "additionalInterfaces"} {
		list, _ := card[k].([]any)
		for _, it := range list {
			if m, ok := it.(map[string]any); ok {
				fix(m)
			}
		}
	}
	return json.Marshal(card)
}

// Forwards to the sandbox with the session bearer (replacing the caller's credentials).
func proxy(target *url.URL, rest, token, gw string) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.URL.Path, pr.Out.URL.RawPath = strings.TrimSuffix(target.Path, "/")+rest, ""
			q := pr.Out.URL.Query()
			q.Del("token")
			pr.Out.URL.RawQuery = q.Encode()
			pr.Out.Header.Del("cookie")
			pr.Out.Header.Set("authorization", "Bearer "+token)
		},
		ModifyResponse: func(res *http.Response) error {
			if rest != cardPath || res.StatusCode != 200 {
				return nil
			}
			b, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil {
				return err
			}
			if b, err = rewriteCard(b, gw); err != nil {
				return err
			}
			res.Body = io.NopCloser(bytes.NewReader(b))
			res.ContentLength = int64(len(b))
			res.Header.Set("content-length", fmt.Sprint(len(b)))
			return nil
		},
	}
}

// Hirer's bearer, or the PAYCALL_SESSION_TOKEN of another running session of the same hirer (peer calls).
func gatewayAllowed(ctx context.Context, tok, hirer string, id int64) bool {
	if me, ok := whoami(tok); ok {
		return strings.EqualFold(me.Hex(), hirer)
	}
	rows, _ := pool.Query(ctx, `select id from sessions where lower(hirer) = lower($1) and status = 'running' and id <> $2`, hirer, id)
	peers, _ := pgx.CollectRows(rows, pgx.RowTo[int64])
	for _, p := range peers {
		if hmac.Equal([]byte(sessionToken(p)), []byte(tok)) {
			return true
		}
	}
	return false
}

func gateway(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var hirer, st string
	var sandbox *string
	if pool.QueryRow(r.Context(), `select hirer, status, url from sessions where id = $1`, id).Scan(&hirer, &st, &sandbox) != nil {
		writeJSON(w, 404, obj{"error": "not found"})
		return
	}
	prefix := fmt.Sprintf("/sessions/%d/a2a", id)
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	if rest == "" {
		rest = "/"
	}
	// card is public on the sandbox too; peers fetch it before authenticating
	if !(r.Method == "GET" && rest == cardPath) && !gatewayAllowed(r.Context(), bearerOf(r), hirer, id) {
		writeJSON(w, 401, obj{"error": "hirer bearer (POST /auth) or peer session token required"})
		return
	}
	if st != "running" || sandbox == nil {
		writeJSON(w, 409, obj{"error": "session is " + st})
		return
	}
	target, err := url.Parse(*sandbox)
	if err != nil {
		writeJSON(w, 500, obj{"error": err.Error()})
		return
	}
	proxy(target, rest, sessionToken(id), gatewayURL(id)).ServeHTTP(w, r)
}

func main() {
	ctx := context.Background()
	var err error
	if envKey, err = hex.DecodeString(strings.TrimPrefix(os.Getenv("PAYCALL_ENV_KEY"), "0x")); err != nil || len(envKey) != 32 {
		panic("PAYCALL_ENV_KEY must be 32 bytes hex (openssl rand -hex 32)")
	}
	pool, err = db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		panic(err)
	}
	// no chain.Init: it needs contracts/out; the runner only needs registry.agent + Billing
	var dep struct{ Billing common.Address }
	if b, err := os.ReadFile(chain.Env("DEPLOYMENTS", "contracts/deployments/anvil.json")); err == nil {
		json.Unmarshal(b, &chain.Dep)
		json.Unmarshal(b, &dep)
	}
	if chain.Client, err = ethclient.Dial(chain.Env("RPC_URL", "http://127.0.0.1:8545")); err != nil {
		panic(err)
	}
	initChain(chain.Dep.Registry, dep.Billing)
	// anvil mnemonic #17 = Deploy.s.sol default biller
	billerKey = chain.Env("BILLER_KEY", "0x689af8efa8c651a91ad287602527f3af2fe9f6501a7ac4b061667b5a93e037fd")
	maxSandboxes, _ = strconv.Atoi(chain.Env("PAYCALL_MAX_SANDBOXES", "5"))
	tick, err := time.ParseDuration(chain.Env("BILLING_TICK", "1h"))
	if err != nil {
		panic(err)
	}
	port := chain.Env("RUNNER_PORT", "8083")
	publicURL = strings.TrimSuffix(chain.Env("RUNNER_PUBLIC_URL", "http://127.0.0.1:"+port), "/")
	if chain.Env("SANDBOX", "lightsail") == "docker" {
		sb = Docker{}
	} else if sb, err = newLightsail(ctx); err != nil {
		panic(err)
	}
	if err := startup(ctx); err != nil {
		panic(fmt.Sprint("reconcile: ", err))
	}
	go func() {
		for range time.Tick(tick) {
			billingTick(ctx)
		}
	}()

	mux := http.NewServeMux()
	route(mux, "GET /health", func(*http.Request) (int, any) { return 200, obj{"ok": true, "billing": billing != nil} })
	route(mux, "POST /auth/nonce", func(*http.Request) (int, any) {
		n := newNonce()
		return 200, obj{"nonce": n, "message": "paycall:" + n}
	})
	route(mux, "POST /auth", func(r *http.Request) (int, any) {
		var b struct {
			Address   common.Address `json:"address"`
			Nonce     string         `json:"nonce"`
			Signature hexutil.Bytes  `json:"signature"`
		}
		if err := decode(r, &b); err != nil {
			return errf(400, "%v", err)
		}
		t, exp, err := login(b.Address, b.Nonce, b.Signature)
		if err != nil {
			return errf(401, "%v", err)
		}
		return 200, obj{"token": t, "expiresAt": exp, "address": b.Address.Hex()}
	})
	route(mux, "GET /hosted-agents", hostedAgents)
	route(mux, "POST /hosted-agents", registerHosted)
	route(mux, "POST /sessions", hire)
	route(mux, "GET /sessions", func(r *http.Request) (int, any) {
		me, ok := caller(r)
		if !ok {
			return errf(401, "bearer required: POST /auth")
		}
		if h := r.URL.Query().Get("hirer"); h != "" && !strings.EqualFold(h, me.Hex()) {
			return errf(403, "can only list your own sessions")
		}
		return 200, sessions(r.Context(), "lower(hirer) = lower($1)", me.Hex())
	})
	route(mux, "GET /sessions/{id}", func(r *http.Request) (int, any) {
		s, code, body := ownSession(r)
		if s == nil {
			return code, body
		}
		return 200, s
	})
	route(mux, "POST /sessions/{id}/stop", func(r *http.Request) (int, any) {
		s, code, body := ownSession(r)
		if s == nil {
			return code, body
		}
		if !requestStop(r.Context(), s["id"].(int64)) {
			return errf(409, "session is %s", s["status"])
		}
		return 202, sessions(r.Context(), "id = $1", s["id"])[0]
	})
	mux.HandleFunc("GET /sessions/{id}/events", events)
	mux.HandleFunc("/sessions/{id}/a2a/", gateway)

	chain.Log("runner", fmt.Sprintf(":%s gateway %s billing %v tick %s max %d", port, publicURL, billing != nil, tick, maxSandboxes))
	panic(http.ListenAndServe(":"+port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "OPTIONS" {
			h := w.Header()
			h.Set("access-control-allow-origin", "*")
			h.Set("access-control-allow-methods", "GET, POST")
			h.Set("access-control-allow-headers", "content-type, authorization, a2a-version")
			w.WriteHeader(204)
			return
		}
		mux.ServeHTTP(w, r)
	})))
}
