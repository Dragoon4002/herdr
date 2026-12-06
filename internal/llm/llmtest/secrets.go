package llmtest

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/settings"
	"github.com/snehendu098/herdr/internal/vault"
)

// Secrets builds a real vault-backed settings store over a test database.
func Secrets(t *testing.T, pool *pgxpool.Pool) *settings.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, bytes.Repeat([]byte{7}, vault.KEY_SIZE), 0o400); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return &settings.Store{Pool: pool, Vault: v, Env: config.New(func(string) (string, bool) { return "", false })}
}

// SECRET_TABLES are every table where a careless write could land a credential.
var SECRET_TABLES = []string{"agent.llm_connections", "agent.user_profile", "agent.api_tokens", "agent.auth", "shared.secrets"}

// AssertNoPlaintext scans raw rows as text and bytea-as-hex so a secret in any column is caught.
func AssertNoPlaintext(t *testing.T, pool *pgxpool.Pool, secret string) {
	t.Helper()
	for _, table := range SECRET_TABLES {
		var hits int
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+table+` t WHERE position($1 in t::text) > 0
			OR position(encode(convert_to($1, 'UTF8'), 'hex') in t::text) > 0`, secret).Scan(&hits)
		if err != nil || hits != 0 {
			t.Fatalf("%s holds plaintext %q (hits %d, err %v)", table, secret, hits, err)
		}
	}
}
