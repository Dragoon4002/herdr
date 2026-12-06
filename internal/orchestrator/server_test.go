package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/adk/model"

	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
	"github.com/snehendu098/herdr/internal/redisx"
	"github.com/snehendu098/herdr/internal/redisx/redistest"
)

const testPassphrase = "correct horse"

type api struct {
	t      *testing.T
	url    string
	server *Server
	exec   *fakeExec
}

func newAPI(t *testing.T) *api {
	t.Helper()
	store, pool := setupDB(t)
	secrets := llmtest.Secrets(t, pool)
	llmStore := llm.NewStore(pool, secrets)
	gw := llm.New(llmStore, llmStore, func(context.Context, string, map[string]any) {})
	sessions := NewSessions(pool)
	runner := &fakeRunner{verdict: "Buy"}
	exec := &fakeExec{}
	rdb := redistest.Start(t)
	s := &Server{
		Auth:         NewAuth(rdb, pool),
		CommitteeCap: redisx.RateLimiter{Client: rdb, Provider: AGENT_COMMITTEE_RL_KEY, Limit: 2, Window: time.Hour},
		Store:        store, Executor: exec, LLM: llmStore, Settings: secrets, Gateway: gw, Sessions: sessions, Market: newFakeMarket(),
		Waker: NewWaker(runner, store, func(context.Context) bool { return false }), Pipeline: runner,
		Forecast: NewForecastRouter(pool, secrets, "http://forecast.invalid", ""),
		Chat: &Chat{
			Model:    func(ctx context.Context) (model.LLM, error) { return gw.Model(ctx, "chat") },
			Pipeline: runner, Sessions: sessions,
		},
	}
	mux := http.NewServeMux()
	s.Register(mux)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &api{t: t, url: ts.URL, server: s, exec: exec}
}

// do sends the request as Caddy would forward it, with principal in X-Herdr-Principal.
func (a *api) do(method, path, principal string, body any) (int, map[string]any, string) {
	a.t.Helper()
	return a.send(method, path, body, func(req *http.Request) {
		if principal != "" {
			req.Header.Set(PRINCIPAL_HEADER, principal)
		}
	})
}

func (a *api) send(method, path string, body any, edit func(*http.Request)) (int, map[string]any, string) {
	a.t.Helper()
	res := a.raw(method, path, body, edit)
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(text, &out)
	return res.StatusCode, out, string(text)
}

func (a *api) raw(method, path string, body any, edit func(*http.Request)) *http.Response {
	a.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+path, bytes.NewReader(raw))
	edit(req)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	return res
}

func errorCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestChatWithoutLLMReturns409(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/chat", PRINCIPAL_HUMAN, map[string]any{"message": "hi"})
	if status != http.StatusConflict || errorCode(out) != "llm_not_configured" {
		t.Fatalf("status %d out %v", status, out)
	}
}

func TestChatStreamsSSE(t *testing.T) {
	a := newAPI(t)
	scripted := llmtest.New("", llmtest.ToolCall("c", TOOL_COMMITTEE, map[string]any{"asset": "HBAR"}), llmtest.Text("Buy at 0.09"))
	a.server.Chat.Model = func(context.Context) (model.LLM, error) { return scripted, nil }
	status, _, body := a.do("POST", "/chat", PRINCIPAL_HUMAN, map[string]any{"message": "how is HBAR?"})
	for _, want := range []string{"event: tool_call", "event: verdict", "event: token", "event: done", `"session_id":"1"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("status %d body missing %q:\n%s", status, want, body)
		}
	}
	status, out, _ := a.do("GET", "/sessions/1/messages", PRINCIPAL_HUMAN, nil)
	if msgs, _ := out["messages"].([]any); status != 200 || len(msgs) < 3 {
		t.Fatalf("messages status %d %v", status, out)
	}
	status, out, _ = a.do("GET", "/sessions?limit=30", PRINCIPAL_HUMAN, nil)
	list, _ := out["sessions"].([]any)
	if status != 200 || len(list) != 1 || list[0].(map[string]any)["title"] != "how is HBAR?" || list[0].(map[string]any)["id"] != "1" {
		t.Fatalf("sessions status %d %v", status, out)
	}
}

func TestLLMConnectionsNeverLeakKeys(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/llm/connections", PRINCIPAL_HUMAN, map[string]any{"name": "groq", "type": "openai", "base_url": "https://x/v1", "api_key": "gsk_secret"})
	if status != http.StatusCreated {
		t.Fatalf("create %d %v", status, out)
	}
	id := out["id"]
	if status, _, _ := a.do("POST", "/llm/roles", PRINCIPAL_HUMAN, map[string]any{"role": "default", "connection_id": id, "model": "qwen"}); status != 200 {
		t.Fatalf("role %d", status)
	}
	_, _, body := a.do("GET", "/llm/connections", PRINCIPAL_HUMAN, nil)
	if strings.Contains(body, "gsk_secret") || !strings.Contains(body, "groq") {
		t.Fatalf("list body %s", body)
	}
	llmtest.AssertNoPlaintext(t, a.server.Store.pool, "gsk_secret")
	status, out, _ = a.do("GET", "/llm/usage?day=2026-12-06", PRINCIPAL_HUMAN, nil)
	if status != 200 || out["rows"] == nil {
		t.Fatalf("usage %d %v", status, out)
	}
}

func TestEmbedKeyGoesToVaultHumanOnly(t *testing.T) {
	a := newAPI(t)
	if status, out, _ := a.do("GET", "/llm/embedding", PRINCIPAL_HUMAN, nil); status != 200 || out["api_key_set"] != false {
		t.Fatalf("get before %d %v", status, out)
	}
	status, out, body := a.do("PUT", "/llm/embedding", PRINCIPAL_HUMAN, map[string]any{"api_key": "emb_secret"})
	if status != 200 || out["api_key_set"] != true || out["source"] != "user" || strings.Contains(body, "emb_secret") {
		t.Fatalf("put %d %s", status, body)
	}
	llmtest.AssertNoPlaintext(t, a.server.Store.pool, "emb_secret")
	if got, _ := a.server.Settings.EmbedKey(t.Context()); got.Value != "emb_secret" {
		t.Fatalf("vault holds %q", got.Value)
	}
	if status, out, _ := a.do("PUT", "/llm/embedding", "", map[string]any{"api_key": "x"}); status != http.StatusForbidden {
		t.Fatalf("internal caller set embed key: %d %v", status, out)
	}
}

func TestAgentTokensAndHumanOnlyRoutes(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("POST", "/agent-tokens", PRINCIPAL_HUMAN, map[string]any{"name": "laptop", "client": "claude-code", "scopes": []string{"read"}})
	if status != http.StatusCreated {
		t.Fatalf("create token %d %v", status, out)
	}
	token := out["token"].(string)
	llmtest.AssertNoPlaintext(t, a.server.Store.pool, token)
	principal := a.check(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
	if !strings.HasPrefix(principal, PRINCIPAL_AGENT) {
		t.Fatalf("agent principal %q", principal)
	}
	for _, p := range []string{principal, ""} {
		if status, out, _ := a.do("GET", "/llm/connections", p, nil); status != http.StatusForbidden || errorCode(out) != "human_only" {
			t.Fatalf("principal %q reached human-only route: %d %v", p, status, out)
		}
	}
	if status, _, _ := a.do("GET", "/decisions", principal, nil); status != 200 {
		t.Fatalf("agent blocked from decisions: %d", status)
	}
	id := out["agent_token"].(map[string]any)["id"].(float64)
	if status, _, _ := a.do("DELETE", "/agent-tokens/"+jsonNum(id), PRINCIPAL_HUMAN, nil); status != 200 {
		t.Fatalf("revoke %d", status)
	}
	if p := a.check(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }); p != "" {
		t.Fatalf("revoked token still authenticates as %q", p)
	}
}

// check calls /auth/check like Caddy forward_auth and returns the principal, "" on 401.
func (a *api) check(edit func(*http.Request)) string {
	a.t.Helper()
	res := a.raw("GET", "/auth/check", nil, edit)
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return ""
	}
	if res.StatusCode != 200 {
		a.t.Fatalf("auth check status %d", res.StatusCode)
	}
	return res.Header.Get(PRINCIPAL_HEADER)
}

func TestAuthCheckDeniesByDefault(t *testing.T) {
	a := newAPI(t)
	for name, edit := range map[string]func(*http.Request){
		"none":    func(*http.Request) {},
		"bogus":   func(r *http.Request) { r.Header.Set("Authorization", "Bearer hdr_bogus") },
		"cookie":  func(r *http.Request) { r.AddCookie(&http.Cookie{Name: SESSION_COOKIE, Value: "forged"}) },
		"spoofed": func(r *http.Request) { r.Header.Set(PRINCIPAL_HEADER, PRINCIPAL_HUMAN) },
	} {
		if p := a.check(edit); p != "" {
			t.Fatalf("%s authenticated as %q", name, p)
		}
	}
}

func TestSetupLoginSessionLogout(t *testing.T) {
	a := newAPI(t)
	none := func(*http.Request) {}
	if status, out, _ := a.send("POST", "/auth/login", map[string]any{"passphrase": testPassphrase}, none); status != http.StatusConflict || errorCode(out) != "setup_required" {
		t.Fatalf("login before setup %d %v", status, out)
	}
	code := a.setupCode()
	if _, out, body := a.send("GET", "/auth/status", nil, none); out["setup_required"] != true || strings.Contains(body, code) {
		t.Fatalf("status before setup %s", body)
	}
	for _, guess := range []string{"", "AAAAAAAAAA"} {
		body := map[string]any{"passphrase": "attacker-takeover", "setup_code": guess}
		if status, out, _ := a.send("POST", "/auth/setup", body, none); status != http.StatusForbidden || errorCode(out) != "bad_setup_code" {
			t.Fatalf("setup with code %q: %d %v", guess, status, out)
		}
	}
	if status, out, _ := a.send("POST", "/auth/setup", map[string]any{"passphrase": "short", "setup_code": code}, none); status != http.StatusBadRequest {
		t.Fatalf("weak setup %d %v", status, out)
	}
	res := a.raw("POST", "/auth/setup", map[string]any{"passphrase": testPassphrase, "setup_code": " " + strings.ToLower(code)}, none)
	res.Body.Close()
	sessionCookie(t, res)
	if status, out, _ := a.send("POST", "/auth/setup", map[string]any{"passphrase": "attacker-takeover", "setup_code": code}, none); status != http.StatusConflict || errorCode(out) != "already_set_up" {
		t.Fatalf("second setup %d %v", status, out)
	}
	if _, out, _ := a.send("GET", "/auth/status", nil, none); out["passphrase_set"] != true || out["setup_required"] != false {
		t.Fatalf("status %v", out)
	}
	if again, err := a.server.Auth.PrepareSetup(t.Context()); again != "" || err != nil {
		t.Fatalf("setup code reissued after setup: %q %v", again, err)
	}
	if status, _, _ := a.send("POST", "/auth/login", map[string]any{"passphrase": "nope-nope"}, none); status != http.StatusUnauthorized {
		t.Fatalf("wrong passphrase status %d", status)
	}
	res = a.raw("POST", "/auth/login", map[string]any{"passphrase": testPassphrase}, none)
	res.Body.Close()
	cookie := sessionCookie(t, res)
	withCookie := func(r *http.Request) { r.AddCookie(cookie) }
	if p := a.check(withCookie); p != PRINCIPAL_HUMAN {
		t.Fatalf("session principal %q", p)
	}
	llmtest.AssertNoPlaintext(t, a.server.Store.pool, testPassphrase)
	if n, _ := a.server.Auth.redis.Exists(t.Context(), SESSION_PREFIX+cookie.Value).Result(); n != 0 {
		t.Fatal("session id stored in plaintext")
	}
	if status, _, _ := a.send("POST", "/auth/logout", nil, withCookie); status != http.StatusNoContent {
		t.Fatalf("logout %d", status)
	}
	if p := a.check(withCookie); p != "" {
		t.Fatalf("session survived logout as %q", p)
	}
}

func sessionCookie(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if c.Name == SESSION_COOKIE && c.HttpOnly && c.SameSite == http.SameSiteStrictMode && c.Value != "" {
			return c
		}
	}
	t.Fatalf("no HttpOnly SameSite=Strict session cookie, status %d", res.StatusCode)
	return nil
}

func (a *api) setupCode() string {
	a.t.Helper()
	code, err := a.server.Auth.PrepareSetup(a.t.Context())
	if err != nil || len(code) != SETUP_CODE_LEN {
		a.t.Fatalf("setup code %q err %v", code, err)
	}
	return code
}

func (a *api) setUp() {
	a.t.Helper()
	if _, err := a.server.Auth.Setup(a.t.Context(), testPassphrase, a.setupCode()); err != nil {
		a.t.Fatal(err)
	}
}

func (a *api) loginFrom(ip, passphrase string) int {
	a.t.Helper()
	status, _, _ := a.send("POST", "/auth/login", map[string]any{"passphrase": passphrase}, func(r *http.Request) {
		r.Header.Set("X-Forwarded-For", ip+", 10.0.0.9")
	})
	return status
}

func TestLoginRateLimitIsPerClientIP(t *testing.T) {
	a := newAPI(t)
	a.setUp()
	for range LOGIN_LIMIT {
		a.loginFrom("198.51.100.7", "guess")
	}
	if status := a.loginFrom("198.51.100.7", testPassphrase); status != http.StatusTooManyRequests {
		t.Fatalf("attacker ip after %d attempts: %d", LOGIN_LIMIT, status)
	}
	if status := a.loginFrom("203.0.113.5", testPassphrase); status != http.StatusNoContent {
		t.Fatalf("owner locked out by another ip: %d", status)
	}
}

func TestLoginGlobalCeiling(t *testing.T) {
	a := newAPI(t)
	a.setUp()
	a.server.Auth.global.Limit = 2
	statuses := []int{a.loginFrom("192.0.2.1", "guess"), a.loginFrom("192.0.2.2", "guess"), a.loginFrom("192.0.2.3", "guess")}
	if statuses[2] != http.StatusTooManyRequests {
		t.Fatalf("statuses %v", statuses)
	}
}

func TestClientIPPrefersFirstForwardedHop(t *testing.T) {
	r := httptest.NewRequest("POST", "/auth/login", nil)
	r.RemoteAddr = "172.18.0.5:41000"
	if got := clientIP(r); got != "172.18.0.5" {
		t.Fatalf("remote addr fallback %q", got)
	}
	r.Header.Set("X-Forwarded-For", " 198.51.100.7 , 172.18.0.2")
	if got := clientIP(r); got != "198.51.100.7" {
		t.Fatalf("forwarded %q", got)
	}
}

func TestArgonHashRoundTrip(t *testing.T) {
	hash, err := hashPassphrase("pw-long-enough")
	if err != nil || !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("hash %q err %v", hash, err)
	}
	for given, want := range map[string]bool{"pw-long-enough": true, "nope": false} {
		if ok, err := argonMatches(hash, given); err != nil || ok != want {
			t.Fatalf("%q: ok %v err %v", given, ok, err)
		}
	}
}

func TestTriggerUnknownEventIs404AndInboxAck(t *testing.T) {
	a := newAPI(t)
	if status, _, _ := a.do("POST", "/trigger", PRINCIPAL_HUMAN, map[string]any{"event_id": 999}); status != http.StatusNotFound {
		t.Fatalf("trigger status %d", status)
	}
	if status, out, _ := a.do("GET", "/inbox", PRINCIPAL_HUMAN, nil); status != 200 || len(out["items"].([]any)) != 0 {
		t.Fatalf("inbox %d %v", status, out)
	}
	if status, _, _ := a.do("POST", "/inbox/5/ack", PRINCIPAL_HUMAN, nil); status != http.StatusNotFound {
		t.Fatalf("ack missing status %d", status)
	}
}

func TestForecastSettingsEndpoints(t *testing.T) {
	a := newAPI(t)
	status, out, _ := a.do("GET", "/forecast/settings", PRINCIPAL_HUMAN, nil)
	if status != 200 || out["backend"] != BackendBuiltinCPU || out["paths"] != float64(30) {
		t.Fatalf("get %d %v", status, out)
	}
	status, out, body := a.do("PUT", "/forecast/settings", PRINCIPAL_HUMAN, map[string]any{"backend": "off", "token": "secret-token"})
	if status != 200 || out["token_set"] != true || strings.Contains(body, "secret-token") {
		t.Fatalf("put %d %s", status, body)
	}
	if status, out, _ := a.do("PUT", "/forecast/settings", PRINCIPAL_HUMAN, map[string]any{"backend": "warp"}); status != 400 || errorCode(out) != "invalid_settings" {
		t.Fatalf("invalid put %d %v", status, out)
	}
}

func TestForecastLatestProxiesWithBackendToken(t *testing.T) {
	a := newAPI(t)
	var gotAuth, gotQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotQuery = r.Header.Get("Authorization"), r.URL.RawQuery
		if r.URL.Query().Get("asset") != "HBAR" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"code":"not_ready","message":"no forecast yet"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"p_up":0.61,"regime":"up","as_of":"2026-12-06T00:00:00Z"}`)
	}))
	t.Cleanup(upstream.Close)
	a.server.Forecast = NewForecastRouter(a.server.Store.pool, llmtest.Secrets(t, a.server.Store.pool), upstream.URL, "fc-token")
	status, out, body := a.do("GET", "/forecast/latest?asset=HBAR&tf=4h", PRINCIPAL_HUMAN, nil)
	if status != 200 || out["p_up"] != 0.61 || strings.Contains(body, "fc-token") {
		t.Fatalf("latest %d %s", status, body)
	}
	if gotAuth != "Bearer fc-token" || gotQuery != "asset=HBAR&tf=4h" {
		t.Fatalf("upstream auth %q query %q", gotAuth, gotQuery)
	}
	if status, out, _ := a.do("GET", "/forecast/latest?asset=SAUCE", PRINCIPAL_HUMAN, nil); status != 404 || errorCode(out) != "not_ready" {
		t.Fatalf("not ready %d %v", status, out)
	}
	if status, out, _ := a.do("GET", "/forecast/latest", PRINCIPAL_HUMAN, nil); status != 400 || errorCode(out) != "asset_required" {
		t.Fatalf("missing asset %d %v", status, out)
	}
}

func jsonNum(f float64) string {
	raw, _ := json.Marshal(f)
	return string(raw)
}

func TestExecuteDecisionNeedsHumanAndRunsOnce(t *testing.T) {
	a := newAPI(t)
	id, err := a.server.Store.SaveDecision(t.Context(), Decision{
		Trigger: json.RawMessage(`{}`), Source: SOURCE_USER, Asset: "HBAR", InputsHash: "h", Verdict: "Buy",
		Action: &svc.Action{Type: "swap", AssetIn: "USDC", AssetOut: "HBAR", Amount: "1", Decimals: 6, Source: SOURCE_COMMITTEE},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/decisions/" + jsonNum(float64(id)) + "/execute"
	if status, _, _ := a.do("POST", path, "agent:1", nil); status != http.StatusForbidden && status != http.StatusUnauthorized {
		t.Fatalf("agent executed: %d", status)
	}
	if status, out, _ := a.do("POST", path, PRINCIPAL_HUMAN, nil); status != 200 || out["proposal"] == nil {
		t.Fatalf("execute %d %v", status, out)
	}
	if status, out, _ := a.do("POST", path, PRINCIPAL_HUMAN, nil); status != http.StatusConflict || errorCode(out) != "not_executable" {
		t.Fatalf("second execute %d %v", status, out)
	}
	if len(a.exec.proposed) != 1 || a.exec.proposed[0].Source != SOURCE_USER || a.exec.proposed[0].DecisionID != id {
		t.Fatalf("proposed %+v", a.exec.proposed)
	}
}

func TestHumanTriggersCommitteeForAnAsset(t *testing.T) {
	a := newAPI(t)
	body := map[string]any{"asset": "NVDA", "kind": "stock", "skip_filter": true}
	if status, _, _ := a.do("POST", "/trigger", PRINCIPAL_AGENT+"1", body); status != http.StatusUnauthorized && status != http.StatusForbidden {
		t.Fatalf("agent asset trigger: %d", status)
	}
	release := a.server.gate.hold(t, "NVDA")
	if status, out, _ := a.do("POST", "/trigger", PRINCIPAL_HUMAN, body); status != http.StatusConflict || errorCode(out) != "asset_running" {
		t.Fatalf("busy asset: %d %v", status, out)
	}
	release()
	if status, _, _ := a.do("POST", "/trigger", PRINCIPAL_HUMAN, body); status != http.StatusAccepted {
		t.Fatalf("human asset trigger: %d", status)
	}
	runner := a.server.Pipeline.(*fakeRunner)
	waitFor(t, func() bool { return runner.count() == 1 })
	req := runner.last()
	if req.Asset != "NVDA" || req.Kind != "stock" || req.Source != SOURCE_USER || !req.SkipFilter || req.Act || !req.Fresh {
		t.Fatalf("request %+v", req)
	}
	if status, _, _ := a.do("POST", "/trigger", PRINCIPAL_HUMAN, map[string]any{"asset": "NVDA", "kind": "bond"}); status != http.StatusBadRequest {
		t.Fatalf("bad kind: %d", status)
	}
}

func (g *runGate) hold(t *testing.T, asset string) func() {
	t.Helper()
	done, err := g.start(asset)
	if err != nil {
		t.Fatal(err)
	}
	return done
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAgentTriggersCountAgainstDailyCommitteeCap(t *testing.T) {
	a := newAPI(t)
	var id int64
	err := pgx.BeginFunc(t.Context(), a.server.Store.pool, func(tx pgx.Tx) error {
		var err error
		id, err = events.Publish(t.Context(), tx, events.Draft{Source: "test", Type: events.MonitorFired, Severity: events.Info, Payload: map[string]any{"asset": "HBAR"}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := a.server.Store.CreateToken(t.Context(), "bot", "bot", nil)
	if err != nil {
		t.Fatal(err)
	}
	agent := PRINCIPAL_AGENT + jsonNum(float64(tok.ID))
	body := map[string]any{"event_id": id}
	statuses := []int{}
	for range 3 {
		status, _, _ := a.do("POST", "/trigger", agent, body)
		statuses = append(statuses, status)
		time.Sleep(50 * time.Millisecond)
	}
	if statuses[2] != http.StatusTooManyRequests {
		t.Fatalf("statuses %v", statuses)
	}
	if status, _, _ := a.do("POST", "/trigger", PRINCIPAL_HUMAN, body); status != http.StatusAccepted {
		t.Fatalf("human trigger capped: %d", status)
	}
}

func TestLoginUnlocksWalletWithSamePassphrase(t *testing.T) {
	a := newAPI(t)
	none := func(*http.Request) {}
	code, _ := a.server.Auth.PrepareSetup(t.Context())
	if status, _, _ := a.send("POST", "/auth/setup", map[string]any{"passphrase": testPassphrase, "setup_code": code}, none); status != http.StatusNoContent {
		t.Fatalf("setup %d", status)
	}
	var got []string
	a.server.UnlockWallet = func(_ context.Context, p string) error { got = append(got, p); return nil }
	if status, _, _ := a.send("POST", "/auth/login", map[string]any{"passphrase": "nope-nope"}, none); status != http.StatusUnauthorized {
		t.Fatalf("bad login %d", status)
	}
	if status, _, _ := a.send("POST", "/auth/login", map[string]any{"passphrase": testPassphrase}, none); status != http.StatusNoContent {
		t.Fatalf("login %d", status)
	}
	if len(got) != 1 || got[0] != testPassphrase {
		t.Fatalf("unlock calls %v", len(got))
	}
}

func TestDraftStrategyCompilesPlainEnglish(t *testing.T) {
	a := newAPI(t)
	a.server.Chat.Compile = func(_ context.Context, text string) (CompileResult, error) {
		if text != "buy HBAR when RSI < 30" {
			t.Fatalf("text %q", text)
		}
		return CompileResult{Spec: json.RawMessage(`{"assets":["HBAR"]}`), Validation: svc.Validation{Valid: true}}, nil
	}
	status, out, raw := a.do("POST", "/strategies/draft", PRINCIPAL_HUMAN, map[string]any{"prompt": "buy HBAR when RSI < 30"})
	if status != http.StatusOK || out["kind"] != "spec" || out["valid"] != true || out["spec"] == nil {
		t.Fatalf("status %d body %s", status, raw)
	}
	if status, _, _ := a.do("POST", "/strategies/draft", PRINCIPAL_HUMAN, map[string]any{"prompt": " "}); status != http.StatusBadRequest {
		t.Fatalf("blank prompt status %d", status)
	}
}

func fakeModels(t *testing.T, key string) string {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, `{"error":"invalid key"}`, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"qwen/qwen3-32b"},{"id":"llama-3.3-70b"}]}`))
	}))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestListModelsUsesStoredKeyWithoutLeakingIt(t *testing.T) {
	a := newAPI(t)
	base := fakeModels(t, "gsk_secret")
	_, out, _ := a.do("POST", "/llm/connections", PRINCIPAL_HUMAN, map[string]any{"name": "groq", "type": "openai", "base_url": base, "api_key": "gsk_secret"})
	a.do("POST", "/llm/connections", PRINCIPAL_HUMAN, map[string]any{"name": "ollama", "type": "openai", "base_url": "http://ollama:11434/v1"})
	_, list, _ := a.do("GET", "/llm/connections", PRINCIPAL_HUMAN, nil)
	conns, _ := list["connections"].([]any)
	if len(conns) != 2 || conns[0].(map[string]any)["has_key"] != true || conns[1].(map[string]any)["has_key"] != false {
		t.Fatalf("has_key %v", list)
	}
	status, got, body := a.do("POST", "/llm/models", PRINCIPAL_HUMAN, map[string]any{"connection_id": out["id"]})
	models, _ := got["models"].([]any)
	if status != 200 || len(models) != 2 || models[0].(map[string]any)["id"] != "llama-3.3-70b" || strings.Contains(body, "gsk_secret") {
		t.Fatalf("models %d %s", status, body)
	}
}

func TestListModelsWithTypedKey(t *testing.T) {
	a := newAPI(t)
	base := fakeModels(t, "gsk_new")
	if status, got, _ := a.do("POST", "/llm/models", PRINCIPAL_HUMAN, map[string]any{"type": "openai", "base_url": base, "api_key": "gsk_new"}); status != 200 || len(got["models"].([]any)) != 2 {
		t.Fatalf("typed key %d %v", status, got)
	}
	cases := []struct {
		body   map[string]any
		status int
		code   string
	}{
		{map[string]any{"type": "openai", "base_url": base, "api_key": "wrong"}, http.StatusUnprocessableEntity, "invalid_api_key"},
		{map[string]any{"type": "openai", "base_url": "http://127.0.0.1:1"}, http.StatusBadGateway, "models_unavailable"},
		{map[string]any{"type": "grpc", "base_url": base}, http.StatusBadRequest, "invalid_connection"},
		{map[string]any{"connection_id": 999}, http.StatusNotFound, "not_found"},
	}
	for _, c := range cases {
		if status, out, _ := a.do("POST", "/llm/models", PRINCIPAL_HUMAN, c.body); status != c.status || errorCode(out) != c.code {
			t.Errorf("%v: status %d out %v", c.body, status, out)
		}
	}
	if status, _, _ := a.do("POST", "/llm/models", "", map[string]any{"type": "openai", "base_url": base}); status != http.StatusForbidden {
		t.Fatalf("agent status %d", status)
	}
}
