package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Fund is the executor's GET /fund; amounts are human units, USD values decimal strings.
type Fund struct {
	Vault         string    `json:"vault"`
	NavUSD        Num       `json:"nav_usd"`
	MaxTradeBps   int       `json:"max_trade_bps"`
	AllowedAssets []string  `json:"allowed_assets"`
	Holdings      []Holding `json:"holdings"`
}

type Holding struct {
	Symbol   string `json:"symbol"`
	Amount   string `json:"amount"`
	ValueUSD Num    `json:"value_usd"`
}

// Num accepts both JSON numbers and decimal strings, since on-chain values usually arrive as strings.
type Num float64

func (n *Num) UnmarshalJSON(raw []byte) error {
	s := strings.Trim(string(raw), `"`)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	*n = Num(v)
	return err
}

// Allowed falls back to the holdings list, since the vault reports every allowed token there.
func (f Fund) Allowed() []string {
	if len(f.AllowedAssets) > 0 {
		return f.AllowedAssets
	}
	symbols := []string{}
	for _, h := range f.Holdings {
		symbols = append(symbols, h.Symbol)
	}
	return symbols
}

func (f Fund) Value(symbol string) float64 {
	for _, h := range f.Holdings {
		if h.Symbol == symbol {
			return float64(h.ValueUSD)
		}
	}
	return 0
}

// A live trade posts oracle prices and waits for Hedera receipts before it answers.
const PROPOSE_TIMEOUT = 150 * time.Second

// ExecutorAPI is the executor's plain HTTP surface; trades still go through MCP.
type ExecutorAPI struct{ client }

func NewExecutorAPI(base string) *ExecutorAPI { return &ExecutorAPI{newClient(base)} }

func (e *ExecutorAPI) Fund(ctx context.Context) (Fund, error) {
	var out Fund
	err := e.get(ctx, "/fund", nil, &out)
	return out, err
}

// Manager orders go over HTTP as the human: over MCP the executor would label them agent:mcp and apply AI-only checks.
func (e *ExecutorAPI) ProposeAsHuman(ctx context.Context, a Action) (ProposeResult, error) {
	raw, err := json.Marshal(a)
	if err != nil {
		return ProposeResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.base+"/propose", bytes.NewReader(raw))
	if err != nil {
		return ProposeResult{}, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("X-Herdr-Principal", "human")
	var out ProposeResult
	slow := e.client
	slow.http = &http.Client{Timeout: PROPOSE_TIMEOUT}
	return out, slow.do(req, &out)
}

// Called only right after the human proved the passphrase at login, so it acts as that human.
func (e *ExecutorAPI) UnlockWallet(ctx context.Context, passphrase string) error {
	raw, err := json.Marshal(map[string]string{"passphrase": passphrase})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.base+"/wallet/unlock", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("X-Herdr-Principal", "human")
	return e.do(req, nil)
}
