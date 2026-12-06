package sodax

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	SWAPS_PREFIX = "/v1/swaps"
	StatusSolved = "solved"
	StatusFailed = "failed"
	HEX_BASE     = 16
	DECIMAL_BASE = 10
	ZERO_DATA    = "0x"
)

type IntentParams struct {
	SrcChainKey      string `json:"srcChainKey"`
	DstChainKey      string `json:"dstChainKey"`
	InputToken       string `json:"inputToken"`
	OutputToken      string `json:"outputToken"`
	InputAmount      string `json:"inputAmount"`
	MinOutputAmount  string `json:"minOutputAmount"`
	Deadline         string `json:"deadline"`
	AllowPartialFill bool   `json:"allowPartialFill"`
	SrcAddress       string `json:"srcAddress"`
	DstAddress       string `json:"dstAddress"`
	Solver           string `json:"solver"`
	Data             string `json:"data"`
}

// Both legs on Hedera, same wallet sends and receives.
func NewHederaIntent(inputToken, outputToken, amount, minOut, deadline, wallet string) IntentParams {
	return IntentParams{SrcChainKey: HEDERA_CHAIN_KEY, DstChainKey: HEDERA_CHAIN_KEY, InputToken: inputToken,
		OutputToken: outputToken, InputAmount: amount, MinOutputAmount: minOut, Deadline: deadline,
		SrcAddress: wallet, DstAddress: wallet, Solver: NATIVE_ADDRESS, Data: ZERO_DATA}
}

type EVMTx struct {
	From  string          `json:"from"`
	To    string          `json:"to"`
	Value json.RawMessage `json:"value"`
	Data  string          `json:"data"`
}

// The API has been seen returning value as hex string, decimal string or bare number.
func (t EVMTx) ValueWei() (*big.Int, error) {
	raw := strings.Trim(string(bytes.TrimSpace(t.Value)), `"`)
	if raw == "" || raw == "null" {
		return new(big.Int), nil
	}
	base, digits := DECIMAL_BASE, raw
	if strings.HasPrefix(raw, "0x") {
		base, digits = HEX_BASE, raw[2:]
	}
	value, ok := new(big.Int).SetString(digits, base)
	if !ok || value.Sign() < 0 {
		return nil, fmt.Errorf("%w: tx value %q", ErrUnexpected, raw)
	}
	return value, nil
}

type RelayData struct {
	Address string `json:"address"`
	Payload string `json:"payload"`
}

type CreatedIntent struct {
	Tx        EVMTx           `json:"tx"`
	Intent    json.RawMessage `json:"intent"`
	RelayData RelayData       `json:"relayData"`
}

type SubmitRequest struct {
	TxHash        string          `json:"txHash"`
	SrcChainKey   string          `json:"srcChainKey"`
	WalletAddress string          `json:"walletAddress"`
	Intent        json.RawMessage `json:"intent"`
	RelayData     string          `json:"relayData"`
}

type TxStatus struct {
	Status          string          `json:"status"`
	FailedAtStep    string          `json:"failedAtStep"`
	FailureReason   string          `json:"failureReason"`
	UserMessage     string          `json:"userMessage"`
	IntentCancelled bool            `json:"intentCancelled"`
	Result          json.RawMessage `json:"result"`
}

func (s TxStatus) Terminal() bool { return s.Status == StatusSolved || s.Status == StatusFailed }

func (c *Client) Deadline(ctx context.Context, offset time.Duration) (string, error) {
	var resp struct {
		Deadline string `json:"deadline"`
	}
	path := SWAPS_PREFIX + "/deadline?offsetSeconds=" + strconv.Itoa(int(offset.Seconds()))
	err := c.get(ctx, path, &resp)
	return resp.Deadline, err
}

func (c *Client) AllowanceValid(ctx context.Context, p IntentParams) (bool, error) {
	var resp struct {
		Valid bool `json:"valid"`
	}
	err := c.post(ctx, SWAPS_PREFIX+"/allowance/check", p, &resp)
	return resp.Valid, err
}

// resetTx must confirm before tx for tokens that refuse non-zero to non-zero allowance changes.
func (c *Client) ApproveTxs(ctx context.Context, p IntentParams) ([]EVMTx, error) {
	var resp struct {
		Tx      EVMTx  `json:"tx"`
		ResetTx *EVMTx `json:"resetTx"`
	}
	if err := c.post(ctx, SWAPS_PREFIX+"/approve", p, &resp); err != nil {
		return nil, err
	}
	if resp.ResetTx != nil {
		return []EVMTx{*resp.ResetTx, resp.Tx}, nil
	}
	return []EVMTx{resp.Tx}, nil
}

func (c *Client) CreateIntent(ctx context.Context, p IntentParams) (CreatedIntent, error) {
	var created CreatedIntent
	err := c.post(ctx, SWAPS_PREFIX+"/intents", p, &created)
	return created, err
}

// Idempotent on (txHash, srcChainKey): retrying returns "duplicate".
func (c *Client) SubmitTx(ctx context.Context, req SubmitRequest) (string, error) {
	var resp struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	err := c.post(ctx, SWAPS_PREFIX+"/submit-tx", req, &resp)
	return resp.Data.Status, err
}

func (c *Client) TxStatus(ctx context.Context, txHash string) (TxStatus, error) {
	var resp struct {
		Data TxStatus `json:"data"`
	}
	query := url.Values{"txHash": {txHash}, "srcChainKey": {HEDERA_CHAIN_KEY}}
	err := c.get(ctx, SWAPS_PREFIX+"/submit-tx/status?"+query.Encode(), &resp)
	return resp.Data, err
}

func (c *Client) IntentByTx(ctx context.Context, txHash string) (json.RawMessage, error) {
	var intent json.RawMessage
	err := c.get(ctx, SWAPS_PREFIX+"/intents/"+url.PathEscape(txHash), &intent)
	return intent, err
}

func (c *Client) CancelIntentTx(ctx context.Context, intent json.RawMessage) (EVMTx, error) {
	var resp struct {
		Tx EVMTx `json:"tx"`
	}
	body := map[string]any{"srcChainKey": HEDERA_CHAIN_KEY, "intent": intent}
	err := c.post(ctx, SWAPS_PREFIX+"/intents/cancel", body, &resp)
	return resp.Tx, err
}
