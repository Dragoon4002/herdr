package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/config"
)

const (
	HEDERA_RPC_KEY     = "hedera_rpc_url"
	SODAX_KEY          = "sodax_api_key"
	DEFAULT_HEDERA_RPC = "https://mainnet.hashio.io/api"
	HEDERA_MAINNET_ID  = "0x127"
)

var ErrWrongChain = errors.New("settings: rpc is not hedera mainnet")

func Get(ctx context.Context, pool *pgxpool.Pool, key string) (string, bool, error) {
	var value string
	err := pool.QueryRow(ctx, `SELECT value FROM shared.settings WHERE key = $1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("settings: get %s: %w", key, err)
	}
	return value, true, nil
}

func Set(ctx context.Context, pool *pgxpool.Pool, key, value string) error {
	_, err := pool.Exec(ctx, `INSERT INTO shared.settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	if err != nil {
		return fmt.Errorf("settings: set %s: %w", key, err)
	}
	return nil
}

// Read per use so an onboarding change applies without restarting services.
func HederaRPC(ctx context.Context, pool *pgxpool.Pool, env *config.Env) (string, error) {
	value, ok, err := Get(ctx, pool, HEDERA_RPC_KEY)
	if ok {
		return value, nil
	}
	if fromEnv := env.FirstOf("HEDERA_MAINNET_RPC", "HASHIO_RPC_URL"); fromEnv != "" {
		return fromEnv, err
	}
	return DEFAULT_HEDERA_RPC, err
}

// ponytail: stored in plaintext like .env (same host trust); encrypt with the master passphrase if the db leaves the box.
func SODAXKey(ctx context.Context, pool *pgxpool.Pool, env *config.Env) (string, error) {
	value, ok, err := Get(ctx, pool, SODAX_KEY)
	if ok {
		return value, nil
	}
	return env.String("SODAX_API", ""), err
}

func CheckHederaRPC(ctx context.Context, client *http.Client, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("settings: invalid rpc url")
	}
	chainID, err := fetchChainID(ctx, client, rawURL)
	if err != nil {
		return err
	}
	if chainID != HEDERA_MAINNET_ID {
		return fmt.Errorf("%w: chain id %s", ErrWrongChain, chainID)
	}
	return nil
}

func fetchChainID(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("settings: rpc request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("settings: rpc unreachable") // the url may embed an api key: never echo it
	}
	defer resp.Body.Close()
	var out struct{ Result string }
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Result == "" {
		return "", fmt.Errorf("settings: rpc returned %d without chain id", resp.StatusCode)
	}
	return out.Result, nil
}

// Providers put the api key in the path or query, so only scheme and host are shown.
func Mask(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "…"
	}
	return u.Scheme + "://" + u.Host + "/…"
}
