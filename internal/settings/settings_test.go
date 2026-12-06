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
	return config.New(func(k string) (string, bool) {
		v, ok := vars[k]
		if k == NETWORK_ENV && !ok {
			return string(Mainnet), true
		}
		return v, ok
	})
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
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x127"), Mainnet); err != nil {
		t.Fatalf("mainnet rejected: %v", err)
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x128"), Mainnet); err == nil {
		t.Fatal("testnet accepted on mainnet")
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x128"), Testnet); err != nil {
		t.Fatalf("testnet rejected on testnet: %v", err)
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, rpcServer(t, "0x127"), Testnet); err == nil {
		t.Fatal("mainnet accepted on testnet")
	}
	if err := CheckHederaRPC(ctx, http.DefaultClient, "ftp://x", Mainnet); err == nil {
		t.Fatal("non-http url accepted")
	}
}

func TestNetworkDefaultsToTestnet(t *testing.T) {
	cases := map[string]Network{"": Testnet, "testnet": Testnet, "MAINNET": Mainnet, "junk": Testnet}
	for raw, want := range cases {
		if got := ParseNetwork(raw); got != want {
			t.Errorf("%q: got %s want %s", raw, got, want)
		}
	}
	if Testnet.ChainID() != "0x128" || Mainnet.ChainID() != "0x127" {
		t.Fatal("chain ids")
	}
	if Testnet.MirrorURL() != "https://testnet.mirrornode.hedera.com" || Testnet.TxURL("0xab") != "https://hashscan.io/testnet/transaction/0xab" {
		t.Fatal("testnet urls")
	}
}

func TestTestnetRPCIgnoresSavedMainnetURL(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	s := store(t, pool, map[string]string{NETWORK_ENV: "testnet"})
	if err := s.SetSecret(ctx, HEDERA_RPC_KEY, "https://mainnet-db"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.HederaRPC(ctx); got.Value != DEFAULT_TESTNET_RPC || got.Source != SOURCE_DEFAULT {
		t.Fatalf("default %+v", got)
	}
	s = store(t, pool, map[string]string{NETWORK_ENV: "testnet", TESTNET_RPC_ENV: "https://my-testnet"})
	if got, _ := s.HederaRPC(ctx); got.Value != "https://my-testnet" || got.Source != SOURCE_ENV {
		t.Fatalf("env %+v", got)
	}
}

func TestFundVaultRoundTrip(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	s := store(t, pool, map[string]string{FUND_VAULT_ENV: "0xenv"})
	if got, _ := s.FundVault(ctx); got != "0xenv" {
		t.Fatalf("env fallback %q", got)
	}
	if err := s.SetFundVault(ctx, "0xdb"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.FundVault(ctx); got != "0xdb" {
		t.Fatalf("saved %q", got)
	}
}

func TestMaskHidesPathAndQuery(t *testing.T) {
	got := Mask("https://mainnet.hedera.validationcloud.io/v1/SECRETKEY?x=1")
	if got != "https://mainnet.hedera.validationcloud.io/…" {
		t.Fatalf("got %q", got)
	}
}
