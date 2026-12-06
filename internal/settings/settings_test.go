package settings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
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
		if got, _ := HederaRPC(ctx, pool, envOf(c.env)); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	if err := Set(ctx, pool, HEDERA_RPC_KEY, "https://db"); err != nil {
		t.Fatal(err)
	}
	env := envOf(map[string]string{"HEDERA_MAINNET_RPC": "https://env"})
	if got, _ := HederaRPC(ctx, pool, env); got != "https://db" {
		t.Fatalf("db value must win, got %q", got)
	}
}

func TestSODAXKeyPrecedence(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	if got, _ := SODAXKey(ctx, pool, envOf(nil)); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
	env := envOf(map[string]string{"SODAX_API": "env-key"})
	if got, _ := SODAXKey(ctx, pool, env); got != "env-key" {
		t.Fatalf("env fallback, got %q", got)
	}
	if err := Set(ctx, pool, SODAX_KEY, "db-key"); err != nil {
		t.Fatal(err)
	}
	if got, _ := SODAXKey(ctx, pool, env); got != "db-key" {
		t.Fatalf("db value must win, got %q", got)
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
