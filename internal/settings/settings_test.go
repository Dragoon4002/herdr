package settings

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/vault/vaulttest"
)

func setup(t *testing.T) *pgxpool.Pool {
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
	return pool
}

func store(t *testing.T, pool *pgxpool.Pool, vars map[string]string) *Store {
	t.Helper()
	return &Store{Pool: pool, Vault: vaulttest.New(t), Env: envOf(vars)}
}

func envOf(vars map[string]string) *config.Env {
	return config.New(func(k string) (string, bool) { v, ok := vars[k]; return v, ok })
}

func TestHederaRPCPrecedence(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"default", nil, DEFAULT_HEDERA_RPC},
		{"legacy env", map[string]string{"HASHIO_RPC_URL": "https://legacy"}, "https://legacy"},
		{"env", map[string]string{"HASHIO_RPC_URL": "https://legacy", "HEDERA_MAINNET_RPC": "https://env"}, "https://env"},
	}
	for _, c := range cases {
		if got, _ := store(t, pool, c.env).HederaRPC(ctx); got.Value != c.want {
			t.Errorf("%s: got %q want %q", c.name, got.Value, c.want)
		}
	}
	s := store(t, pool, map[string]string{"HEDERA_MAINNET_RPC": "https://env"})
	if err := s.SetSecret(ctx, HEDERA_RPC_KEY, "https://db"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.HederaRPC(ctx); got.Value != "https://db" || got.Source != SOURCE_USER {
		t.Fatalf("user value must win, got %+v", got)
	}
}

func TestSODAXKeyPrecedence(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	if got, _ := store(t, pool, nil).SODAXKey(ctx); got.Value != "" {
		t.Fatalf("want empty, got %q", got.Value)
	}
	s := store(t, pool, map[string]string{"SODAX_API": "env-key"})
	if got, _ := s.SODAXKey(ctx); got.Value != "env-key" || got.Source != SOURCE_ENV {
		t.Fatalf("env fallback, got %+v", got)
	}
	if err := s.SetSecret(ctx, SODAX_KEY, "db-key"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SODAXKey(ctx); got.Value != "db-key" {
		t.Fatalf("user value must win, got %q", got.Value)
	}
}

func TestEmbedKeyPrefersVaultOverEnv(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	s := store(t, pool, map[string]string{"EMBED_API_KEY": "env-key"})
	if got, _ := s.EmbedKey(ctx); got.Value != "env-key" || got.Source != SOURCE_ENV {
		t.Fatalf("env fallback, got %+v", got)
	}
	if err := s.SetSecret(ctx, EMBED_KEY, "db-key"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.EmbedKey(ctx); got.Value != "db-key" || got.Source != SOURCE_USER {
		t.Fatalf("user value must win, got %+v", got)
	}
}

func TestSecretEncryptedAtRest(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	if err := store(t, pool, nil).SetSecret(ctx, SODAX_KEY, "plain-key"); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM shared.secrets WHERE name = $1`, SODAX_KEY).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("plain-key")) {
		t.Fatal("secret stored in plaintext")
	}
}

func TestSecretOrEnvFallback(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	s := store(t, pool, map[string]string{"TELEGRAM_CHAT_ID": "42"})
	if got, _ := s.SecretOr(ctx, TELEGRAM_CHAT_KEY, "TELEGRAM_CHAT_ID"); got.Value != "42" || got.Source != SOURCE_ENV {
		t.Fatalf("env fallback, got %+v", got)
	}
	if got, _ := s.SecretOr(ctx, TELEGRAM_TOKEN_KEY, "TELEGRAM_BOT_TOKEN"); got.Value != "" || got.Source != SOURCE_DEFAULT {
		t.Fatalf("unset, got %+v", got)
	}
}

func rpcServer(t *testing.T, chainID string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"` + chainID + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestCheckHederaRPC(t *testing.T) {
	ctx := context.Background()
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x127")); err != nil {
		t.Fatalf("mainnet rejected: %v", err)
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x128")); err == nil {
		t.Fatal("testnet accepted")
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, "ftp://x"); err == nil {
		t.Fatal("non-http url accepted")
	}
}

func TestMaskHidesPathAndQuery(t *testing.T) {
	got := Mask("https://mainnet.hedera.validationcloud.io/v1/SECRETKEY?x=1")
	if got != "https://mainnet.hedera.validationcloud.io/…" {
		t.Fatalf("got %q", got)
	}
}
