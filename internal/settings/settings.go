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
	"github.com/snehendu098/herdr/internal/vault"
)

const (
	HEDERA_RPC_KEY     = "hedera_rpc_url"
	SODAX_KEY          = "sodax_api_key"
	TELEGRAM_TOKEN_KEY = "telegram_bot_token"
	TELEGRAM_CHAT_KEY  = "telegram_chat_id"
	EMBED_KEY          = "embed_api_key"
	DEFAULT_HEDERA_RPC = "https://mainnet.hashio.io/api"
	HEDERA_MAINNET_ID  = "0x127"

	SOURCE_USER    = "user"
	SOURCE_ENV     = "env"
	SOURCE_DEFAULT = "default"
)

var ErrWrongChain = errors.New("settings: rpc is on the wrong hedera network")

type Store struct {
	Pool  *pgxpool.Pool
	Vault *vault.Vault
	Env   *config.Env
}

type Value struct {
	Value  string
	Source string
}

func (s *Store) SetSecret(ctx context.Context, name, value string) error {
	blob, err := s.Vault.Seal(name, []byte(value))
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO shared.secrets (name, ciphertext) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET ciphertext = EXCLUDED.ciphertext, updated_at = now()`, name, blob)
	if err != nil {
		return fmt.Errorf("settings: store %s: %w", name, err)
	}
	return nil
}

func (s *Store) Secret(ctx context.Context, name string) (string, bool, error) {
	var blob []byte
	err := s.Pool.QueryRow(ctx, `SELECT ciphertext FROM shared.secrets WHERE name = $1`, name).Scan(&blob)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("settings: load %s: %w", name, err)
	}
	plain, err := s.Vault.Open(name, blob)
	if err != nil {
		return "", false, fmt.Errorf("settings: %s: %w", name, err)
	}
	return string(plain), true, nil
}

// Read per use so an onboarding change applies without restarting services.
func (s *Store) SecretOr(ctx context.Context, name string, envKeys ...string) (Value, error) {
	value, ok, err := s.Secret(ctx, name)
	if ok {
		return Value{value, SOURCE_USER}, nil
	}
	if fromEnv := s.Env.FirstOf(envKeys...); fromEnv != "" {
		return Value{fromEnv, SOURCE_ENV}, err
	}
	return Value{"", SOURCE_DEFAULT}, err
}

func (s *Store) HederaRPC(ctx context.Context) (Value, error) {
	if s.Network() == Testnet {
		return s.testnetRPC(), nil
	}
	v, err := s.SecretOr(ctx, HEDERA_RPC_KEY, "HEDERA_MAINNET_RPC", "HASHIO_RPC_URL")
	if v.Value == "" {
		v.Value = DEFAULT_HEDERA_RPC
	}
	return v, err
}

func (s *Store) SODAXKey(ctx context.Context) (Value, error) {
	return s.SecretOr(ctx, SODAX_KEY, "SODAX_API")
}

func (s *Store) EmbedKey(ctx context.Context) (Value, error) {
	return s.SecretOr(ctx, EMBED_KEY, "EMBED_API_KEY")
}

func CheckHederaRPC(ctx context.Context, client *http.Client, rawURL string, network Network) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("settings: invalid rpc url")
	}
	chainID, err := fetchChainID(ctx, client, rawURL)
	if err != nil {
		return err
	}
	if chainID != network.ChainID() {
		return fmt.Errorf("%w: chain id %s", ErrWrongChain, chainID)
	}
	return nil
}

func fetchChainID(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("settings: rpc request failed")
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
