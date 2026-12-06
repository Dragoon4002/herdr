package hcs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	hiero "github.com/hiero-ledger/hiero-sdk-go/v2/sdk"

	"github.com/snehendu098/herdr/internal/config"
	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	DEFAULT_MIRROR_URL   = "https://testnet.mirrornode.hedera.com"
	OPERATOR_KEY_ENV     = "HEDERA_TESTNET_OPERATOR_KEY"
	HTTP_TIMEOUT         = 15 * time.Second
)

var ErrNoOperator = errors.New("hcs: no operator key configured")

type Config struct {
	MirrorURL   string
	OperatorEVM string
	OperatorKey string
}

// Client is safe for concurrent use; without an operator key every write is a logged no-op.
type Client struct {
	sdk     *hiero.Client
	account string
	mirror  string
	http    *http.Client
	noopLog sync.Once
}

func ConfigFromEnv(env *config.Env) Config {
	return Config{
		MirrorURL:   env.String("HEDERA_MIRROR_URL", DEFAULT_MIRROR_URL),
		OperatorEVM: env.String("HERDR_OPERATOR_EVM", ""),
		OperatorKey: env.String(OPERATOR_KEY_ENV, ""),
	}
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	c := &Client{mirror: strings.TrimRight(orDefault(cfg.MirrorURL, DEFAULT_MIRROR_URL), "/"), http: &http.Client{Timeout: HTTP_TIMEOUT}}
	if cfg.OperatorKey == "" {
		return c, nil
	}
	key, err := hiero.PrivateKeyFromStringECDSA(strings.TrimPrefix(cfg.OperatorKey, "0x"))
	if err != nil {
		return nil, errors.New("hcs: operator key is not ECDSA secp256k1 hex") // never wrap: the parse error may echo key bytes
	}
	// The key's own EVM address finds its account, so any manager's key works without extra config.
	evm := orDefault(cfg.OperatorEVM, "0x"+key.PublicKey().ToEvmAddress())
	account, err := hedera.Mirror{BaseURL: c.mirror, HTTP: c.http}.Account(ctx, evm)
	if err != nil {
		return nil, fmt.Errorf("hcs: operator account lookup: %w", err)
	}
	id, err := hiero.AccountIDFromString(account.Account)
	if err != nil {
		return nil, fmt.Errorf("hcs: operator account %q: %w", account.Account, err)
	}
	c.sdk, c.account = hiero.ClientForTestnet().SetOperator(id, key), account.Account
	return c, nil
}

func (c *Client) Account() string { return c.account }

func (c *Client) Close() error {
	if c.sdk == nil {
		return nil
	}
	return c.sdk.Close()
}

func (c *Client) CreateTopic(memo string) (string, error) {
	if c.sdk == nil {
		return "", ErrNoOperator
	}
	resp, err := hiero.NewTopicCreateTransaction().SetTopicMemo(ClampMemo(memo)).SetSubmitKey(c.sdk.GetOperatorPublicKey()).Execute(c.sdk)
	if err != nil {
		return "", fmt.Errorf("hcs: create topic: %w", err)
	}
	receipt, err := resp.GetReceipt(c.sdk)
	if err != nil || receipt.TopicID == nil {
		return "", fmt.Errorf("hcs: topic receipt: %w", errors.Join(err, errors.New("no topic id")))
	}
	return receipt.TopicID.String(), nil
}

func (c *Client) Publish(ctx context.Context, topicID string, msg any) error {
	body, err := Encode(msg)
	if err != nil {
		return err
	}
	if c.sdk == nil {
		c.noopLog.Do(func() { slog.Warn("hcs: " + OPERATOR_KEY_ENV + " unset, messages are not published") })
		return nil
	}
	topic, err := hiero.TopicIDFromString(topicID)
	if err != nil {
		return fmt.Errorf("hcs: topic id %q: %w", topicID, err)
	}
	resp, err := hiero.NewTopicMessageSubmitTransaction().SetTopicID(topic).SetMessage(body).Execute(c.sdk)
	if err != nil {
		return fmt.Errorf("hcs: submit: %w", err)
	}
	if _, err := resp.GetReceipt(c.sdk); err != nil {
		return fmt.Errorf("hcs: submit receipt: %w", errors.Join(err, ctx.Err()))
	}
	return nil
}

func (c *Client) SetAccountMemo(memo string) error {
	if c.sdk == nil {
		return ErrNoOperator
	}
	resp, err := hiero.NewAccountUpdateTransaction().SetAccountID(c.sdk.GetOperatorAccountID()).SetAccountMemo(memo).Execute(c.sdk)
	if err != nil {
		return fmt.Errorf("hcs: account memo: %w", err)
	}
	if _, err := resp.GetReceipt(c.sdk); err != nil {
		return fmt.Errorf("hcs: account memo receipt: %w", err)
	}
	return nil
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// Hedera rejects topic memos over 100 bytes (MEMO_TOO_LONG).
const MAX_MEMO_BYTES = 100

func ClampMemo(memo string) string {
	if len(memo) <= MAX_MEMO_BYTES {
		return memo
	}
	return memo[:MAX_MEMO_BYTES]
}
