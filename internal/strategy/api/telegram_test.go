package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/vault/vaulttest"
)

func telegramServer(t *testing.T) (*httptest.Server, *settings.Store) {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := &settings.Store{Pool: pool, Vault: vaulttest.New(t), Env: config.New(func(string) (string, bool) { return "", false })}
	mux := http.NewServeMux()
	registerTelegram(mux, store)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, store
}

func send(t *testing.T, method, url, principal, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	if principal != "" {
		req.Header.Set(PRINCIPAL_HEADER, principal)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestTelegramSettingsHumanOnly(t *testing.T) {
	srv, _ := telegramServer(t)
	body := `{"bot_token":"123:abc","chat_id":"42"}`
	for _, p := range []string{"", "agent:7"} {
		if code, _ := send(t, http.MethodPut, srv.URL+"/integrations/telegram", p, body); code != http.StatusForbidden {
			t.Errorf("principal %q: status %d, want 403", p, code)
		}
	}
}

func TestTelegramSettingsRoundTripNeverReturnsToken(t *testing.T) {
	srv, store := telegramServer(t)
	if code, _ := send(t, http.MethodPut, srv.URL+"/integrations/telegram", "human", `{"bot_token":"123:abc","chat_id":"42"}`); code != http.StatusNoContent {
		t.Fatalf("put status %d", code)
	}
	code, out := send(t, http.MethodGet, srv.URL+"/integrations/telegram", "human", "")
	if code != http.StatusOK || out["configured"] != true || out["chat_id"] != "42" {
		t.Fatalf("get %d %v", code, out)
	}
	if _, leaked := out["bot_token"]; leaked {
		t.Fatal("token returned")
	}
	if got, _ := store.SecretOr(context.Background(), settings.TELEGRAM_TOKEN_KEY); got.Value != "123:abc" {
		t.Fatalf("stored token %q", got.Value)
	}
}

func TestTelegramSettingsRejectsIncomplete(t *testing.T) {
	srv, _ := telegramServer(t)
	if code, _ := send(t, http.MethodPut, srv.URL+"/integrations/telegram", "human", `{"bot_token":""}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", code)
	}
}
