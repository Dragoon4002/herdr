package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/sodax"
	"github.com/snehendu098/herdr/internal/vault/vaulttest"
)

const (
	goodKey = "sodax-good-key"
	rpcPath = "/v1/secret-rpc-key"
)

func rpcServer(t *testing.T, chainID string) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"` + chainID + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + rpcPath
}

func sodaxServer(t *testing.T) *sodax.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"quotedAmount":"1"}`))
	}))
	t.Cleanup(srv.Close)
	return &sodax.Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

func networkServer(t *testing.T) (*httptest.Server, *settings.Store) {
	srv, h := server(t)
	h.Settings = &settings.Store{Pool: h.Engine.DB, Vault: vaulttest.New(t), Env: config.New(func(k string) (string, bool) { return "mainnet", k == settings.NETWORK_ENV })}
	h.SodaxBase = sodaxServer(t)
	return srv, h.Settings
}

func TestNetworkSettingsHumanOnly(t *testing.T) {
	srv, _ := networkServer(t)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		if status, _ := callAs(t, srv, method, "/settings/network", `{}`, "agent:x"); status != http.StatusForbidden {
			t.Errorf("%s by agent: %d", method, status)
		}
	}
}

func TestNetworkSettingsValidateAndMask(t *testing.T) {
	srv, store := networkServer(t)
	ctx := context.Background()
	wrong := `{"hedera_rpc_url":"` + rpcServer(t, "0x128") + `"}`
	if status, body := call(t, srv, http.MethodPut, "/settings/network", wrong, true); status != http.StatusUnprocessableEntity || errCode(body) != "rpc_wrong_chain" {
		t.Fatalf("wrong chain %d %v", status, body)
	}
	if status, body := call(t, srv, http.MethodPut, "/settings/network", `{"hedera_rpc_url":"ftp://x"}`, true); status != http.StatusUnprocessableEntity || errCode(body) != "rpc_invalid" {
		t.Fatalf("bad url %d %v", status, body)
	}
	if status, body := call(t, srv, http.MethodPut, "/settings/network", `{"sodax_api_key":"nope"}`, true); status != http.StatusUnprocessableEntity || errCode(body) != "sodax_key_invalid" {
		t.Fatalf("bad key %d %v", status, body)
	}
	rpc := rpcServer(t, settings.HEDERA_MAINNET_ID)
	body := `{"hedera_rpc_url":"` + rpc + `","sodax_api_key":"` + goodKey + `"}`
	if status, out := call(t, srv, http.MethodPut, "/settings/network", body, true); status != http.StatusOK {
		t.Fatalf("put %d %v", status, out)
	}
	if v, _ := store.HederaRPC(ctx); v.Value != rpc || v.Source != settings.SOURCE_USER {
		t.Fatalf("rpc not stored: %+v", v.Source)
	}
	status, out := call(t, srv, http.MethodGet, "/settings/network", "", true)
	raw := strings.Join([]string{out["hedera_rpc"].(map[string]any)["url_masked"].(string)}, "")
	if status != http.StatusOK || out["sodax_key_set"] != true || strings.Contains(raw, rpcPath) {
		t.Fatalf("get %d %v", status, out)
	}
}

func errCode(body map[string]any) any {
	e, _ := body["error"].(map[string]any)
	return e["code"]
}
