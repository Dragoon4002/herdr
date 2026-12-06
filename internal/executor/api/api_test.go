package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/exectest"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/executor/wallet"
	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	mcpToken = "mcp-test-token"
	testKey  = "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291"
)

type accounts struct{}

func (accounts) Account(_ context.Context, id string) (hedera.Account, error) {
	return hedera.Account{Account: id, EVMAddress: "0x71562b71999873db5b286df957af199ec94617f7"}, nil
}

type prices map[string]string

func (p prices) Price(_ context.Context, asset string, _ []string) riskgate.Price {
	px, err := trade.ParsePrice(p[asset])
	if err != nil {
		return riskgate.Price{Stale: true}
	}
	return riskgate.Price{Px: px}
}

func server(t *testing.T) (*httptest.Server, *HTTP) {
	pool := exectest.Pool(t)
	_ = ledger.SeedPaper(context.Background(), pool, trade.USD("10000"))
	eng := &engine.Engine{DB: pool, Prices: prices{"HBAR": "0.25"}, Now: time.Now}
	h := &HTTP{Core: Core{Engine: eng, Wallet: wallet.New(pool, accounts{})}}
	mux := http.NewServeMux()
	h.Register(mux)
	mux.Handle("/mcp", h.MCPHandler(mcpToken))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, h
}

func call(t *testing.T, srv *httptest.Server, method, path, body string, human bool) (int, map[string]any) {
	t.Helper()
	p := ""
	if human {
		p = PRINCIPAL_HUMAN
	}
	return callAs(t, srv, method, path, body, p)
}

func callAs(t *testing.T, srv *httptest.Server, method, path, body, principal string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if principal != "" {
		req.Header.Set(PRINCIPAL_HEADER, principal)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if bytes.Contains(raw, []byte(testKey)) {
		t.Fatalf("%s %s leaked key material", method, path)
	}
	return resp.StatusCode, out
}

func TestHumanOnlyEndpoints(t *testing.T) {
	srv, _ := server(t)
	for _, path := range []string{"/approvals/1", "/limits/pending/1/confirm", "/resume", "/wallet/import", "/wallet/generate", "/wallet/unlock"} {
		status, body := call(t, srv, http.MethodPost, path, `{}`, false)
		code := body["error"].(map[string]any)["code"]
		if status != http.StatusForbidden || code != "human_only" {
			t.Errorf("%s: %d %v", path, status, code)
		}
	}
	status, _ := call(t, srv, http.MethodPost, "/mode", `{"mode":"live","confirmation":"GO LIVE"}`, false)
	if status != http.StatusForbidden {
		t.Fatalf("agent went live: %d", status)
	}
}

func TestAgentPrincipalIsNotHuman(t *testing.T) {
	srv, _ := server(t)
	for _, p := range []string{"agent:abc", "Human", "user"} {
		if status, _ := callAs(t, srv, http.MethodPost, "/resume", `{}`, p); status != http.StatusForbidden {
			t.Errorf("%s resumed: %d", p, status)
		}
	}
}

func lastOrderSource(t *testing.T, h *HTTP) string {
	var src string
	if err := h.Engine.DB.QueryRow(context.Background(), `SELECT source FROM exec.orders ORDER BY id DESC LIMIT 1`).Scan(&src); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestSourceIsSetServerSide(t *testing.T) {
	srv, h := server(t)
	action := func(source string) string {
		return `{"type":"swap","venue":"saucerswap","asset_in":"USDC","asset_out":"HBAR","amount":"1000000","decimals":6,"stop":"0.24","p_up":"0.8","source":"` + source + `"}`
	}
	if status, _ := callAs(t, srv, http.MethodPost, "/propose", action("user"), ""); status != http.StatusForbidden {
		t.Fatalf("service claimed user: %d", status)
	}
	if status, _ := callAs(t, srv, http.MethodPost, "/propose", action("user"), "agent:tok1"); status != http.StatusOK || lastOrderSource(t, h) != "agent:tok1" {
		t.Fatalf("agent source %d %s", status, lastOrderSource(t, h))
	}
	if status, _ := callAs(t, srv, http.MethodPost, "/propose", action("committee"), PRINCIPAL_HUMAN); status != http.StatusOK || lastOrderSource(t, h) != "user" {
		t.Fatalf("human source %d", status)
	}
}

func TestProposeAndPortfolio(t *testing.T) {
	srv, _ := server(t)
	status, body := call(t, srv, http.MethodPost, "/propose",
		`{"type":"swap","venue":"saucerswap","asset_in":"USDC","asset_out":"HBAR","amount":"10000000","decimals":6,"stop":"0.24","p_up":"0.8","source":"committee"}`, false)
	if status != http.StatusOK || body["result"] != "executed" {
		t.Fatalf("propose %d %v", status, body)
	}
	status, body = call(t, srv, http.MethodPost, "/propose", `{"type":"nope","source":"committee"}`, false)
	if status != http.StatusBadRequest || body["error"].(map[string]any)["code"] != "invalid_action" {
		t.Fatalf("bad action %d %v", status, body)
	}
	status, body = call(t, srv, http.MethodGet, "/portfolio", "", false)
	if status != http.StatusOK || body["mode"] != "paper" || len(body["positions"].([]any)) != 1 {
		t.Fatalf("portfolio %d %v", status, body)
	}
}

func TestLimitsLoosenNeedsHuman(t *testing.T) {
	srv, _ := server(t)
	_, body := call(t, srv, http.MethodPost, "/limits", `{"changes":{"per_trade_usd":"40"},"by":"user"}`, false)
	pending := body["pending"].([]any)[0].(map[string]any)
	if pending["by"] != SERVICE_ACTOR {
		t.Fatalf("agent impersonated user: %v", pending["by"])
	}
	status, _ := call(t, srv, http.MethodPost, "/limits/pending/1/confirm", ``, true)
	if status != http.StatusOK {
		t.Fatalf("confirm %d", status)
	}
	_, body = call(t, srv, http.MethodGet, "/limits", "", false)
	if body["limits"].(map[string]any)["per_trade_usd"] != "40" {
		t.Fatalf("limits %v", body)
	}
}

func TestGoLiveNeedsPhrase(t *testing.T) {
	srv, _ := server(t)
	status, _ := call(t, srv, http.MethodPost, "/mode", `{"mode":"live","confirmation":"yes"}`, true)
	if status != http.StatusBadRequest {
		t.Fatalf("wrong phrase %d", status)
	}
	status, body := call(t, srv, http.MethodPost, "/mode", `{"mode":"live","confirmation":"GO LIVE"}`, true)
	if status != http.StatusOK || body["current"] != "live" || body["warning"] == "" || body["paper_stats"] == nil {
		t.Fatalf("go live %d %v", status, body)
	}
}

func TestWalletNeverReturnsKey(t *testing.T) {
	srv, _ := server(t)
	status, body := call(t, srv, http.MethodPost, "/wallet/import",
		`{"private_key":"`+testKey+`","account_id":"0.0.1234","passphrase":"correct horse battery"}`, true)
	if status != http.StatusOK || body["evm_address"] == "" {
		t.Fatalf("import %d %v", status, body)
	}
	status, body = call(t, srv, http.MethodGet, "/wallet", "", false)
	if status != http.StatusOK || body["account_id"] != "0.0.1234" {
		t.Fatalf("wallet %d %v", status, body)
	}
	status, _ = call(t, srv, http.MethodPost, "/wallet/unlock", `{"passphrase":"nope nope nope"}`, true)
	if status != http.StatusUnauthorized {
		t.Fatalf("bad unlock %d", status)
	}
}

func TestWalletGenerateReturnsEncryptedBackupOnce(t *testing.T) {
	srv, _ := server(t)
	status, body := call(t, srv, http.MethodPost, "/wallet/generate", `{"passphrase":"correct horse battery"}`, true)
	backup, _ := body["backup"].(map[string]any)
	if status != http.StatusOK || backup == nil || backup["key_ciphertext"] == "" || backup["kdf_params"] == nil || backup["evm_address"] != body["evm_address"] {
		t.Fatalf("generate %d %v", status, body)
	}
	if _, body = call(t, srv, http.MethodGet, "/wallet", "", false); body["backup"] != nil {
		t.Fatalf("wallet must not return the backup: %v", body)
	}
}

type bearerRT struct{ token string }

func (b bearerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", BEARER_PREFIX+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPNeedsBearer(t *testing.T) {
	srv, _ := server(t)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearerRT{"wrong"}}}
	if _, err := client.Connect(context.Background(), transport, nil); err == nil {
		t.Fatal("connected with wrong token")
	}
}

func TestMCPTools(t *testing.T) {
	srv, h := server(t)
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	transport := &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearerRT{mcpToken}}}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{"cancel", "hcs.log", "limits.get", "limits.propose", "mode.get", "mode.propose", "orders", "pause_all", "portfolio", "propose"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools %v", names)
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "mode.propose", Arguments: map[string]any{"mode": "live"}})
	if err != nil || res.IsError {
		t.Fatalf("mode.propose %+v %v", res, err)
	}
	out, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(out), `"applied":false`) {
		t.Fatalf("agent applied live mode: %s", out)
	}
	args := map[string]any{"type": "swap", "venue": "saucerswap", "asset_in": "USDC", "asset_out": "HBAR",
		"amount": "1000000", "decimals": 6, "stop": "0.24", "p_up": "0.8", "source": "user"}
	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "propose", Arguments: args})
	if err != nil || res.IsError || lastOrderSource(t, h) != MCP_SOURCE {
		t.Fatalf("mcp propose %+v %v", res, err)
	}
}

func TestModeReportsKillSwitch(t *testing.T) {
	srv, _ := server(t)
	if status, _ := call(t, srv, http.MethodPost, "/pause", ``, false); status != http.StatusOK {
		t.Fatalf("pause %d", status)
	}
	status, body := call(t, srv, http.MethodGet, "/mode", "", false)
	if status != http.StatusOK || body["mode"] != "paper" || body["paused"] != true {
		t.Fatalf("mode %d %v", status, body)
	}
}
