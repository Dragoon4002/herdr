// MCP server (stdio) for hosted agents: list, hire, talk over A2A through the runner gateway, stop.
// Acts as the hirer whose key is HIRER_KEY.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"paycall/services/chain"
)

var (
	runner = strings.TrimSuffix(chain.Env("RUNNER_URL", "http://127.0.0.1:8083"), "/")
	key    *ecdsa.PrivateKey

	mu     sync.Mutex
	token  string
	expiry time.Time
)

func bearer(ctx context.Context) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if token != "" && time.Until(expiry) > time.Minute {
		return token, nil
	}
	var n struct{ Nonce, Message string }
	if err := call(ctx, "POST", "/auth/nonce", "", nil, &n); err != nil {
		return "", err
	}
	sig, err := crypto.Sign(accounts.TextHash([]byte(n.Message)), key)
	if err != nil {
		return "", err
	}
	sig[64] += 27
	var t struct {
		Token     string
		ExpiresAt time.Time
	}
	body := map[string]any{"address": crypto.PubkeyToAddress(key.PublicKey), "nonce": n.Nonce, "signature": hexutil.Bytes(sig)}
	if err := call(ctx, "POST", "/auth", "", body, &t); err != nil {
		return "", err
	}
	token, expiry = t.Token, t.ExpiresAt
	return token, nil
}

func call(ctx context.Context, method, path, tok string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, runner+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	if tok != "" {
		req.Header.Set("authorization", "Bearer "+tok)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, b)
	}
	return json.Unmarshal(b, out)
}

func authed(ctx context.Context, method, path string, in any) (any, error) {
	t, err := bearer(ctx)
	if err != nil {
		return nil, err
	}
	var out any
	return out, call(ctx, method, path, t, in, &out)
}

type authTransport struct{ ctx context.Context }

func (a authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t, err := bearer(a.ctx)
	if err != nil {
		return nil, err
	}
	r = r.Clone(r.Context())
	r.Header.Set("authorization", "Bearer "+t)
	return http.DefaultTransport.RoundTrip(r)
}

func text(parts []*a2a.Part) string {
	var b strings.Builder
	for _, p := range parts {
		if s := p.Text(); s != "" {
			b.WriteString(s)
		} else if d := p.Data(); d != nil {
			j, _ := json.Marshal(d)
			b.Write(j)
		}
	}
	return b.String()
}

func sendMessage(ctx context.Context, id int64, msg string) (string, error) {
	hc := &http.Client{Transport: authTransport{ctx}, Timeout: 5 * time.Minute}
	card, err := agentcard.NewResolver(hc).Resolve(ctx, fmt.Sprintf("%s/sessions/%d/a2a%s", runner, id, cardPath))
	if err != nil {
		return "", err
	}
	c, err := a2aclient.NewFromCard(ctx, card, a2aclient.WithJSONRPCTransport(hc))
	if err != nil {
		return "", err
	}
	res, err := c.SendMessage(ctx, &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(msg))})
	if err != nil {
		return "", err
	}
	switch r := res.(type) {
	case *a2a.Message:
		return text(r.Parts), nil
	case *a2a.Task:
		out := []string{}
		for _, a := range r.Artifacts {
			out = append(out, text(a.Parts))
		}
		if m := r.Status.Message; m != nil {
			out = append(out, text(m.Parts))
		}
		return fmt.Sprintf("[task %s %s] %s", r.ID, r.Status.State, strings.Join(out, "\n")), nil
	}
	return fmt.Sprint(res), nil
}

const cardPath = "/.well-known/agent-card.json"

var hireABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[
{"name":"approve","type":"function","inputs":[{"type":"address"},{"type":"uint256"}],"outputs":[{"type":"bool"}]},
{"name":"open","type":"function","inputs":[{"type":"uint256"},{"type":"uint32"}],"outputs":[{"type":"uint256"}]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

type HireIn struct {
	Agents []struct {
		AgentID int64             `json:"agentId"`
		Env     map[string]string `json:"env,omitempty" jsonschema:"hirer env; only the agent's hirerEnvKeys"`
	} `json:"agents"`
	Hours      uint32  `json:"hours,omitempty" jsonschema:"max hours escrowed per agent (default 1)"`
	SessionIDs []int64 `json:"sessionIds,omitempty" jsonschema:"Billing session ids from Billing.open, same order as agents (onchain billing only)"`
}

// No Billing deployed: the runner allocates session ids. Otherwise the hirer's wallet must send approve + open
// first (returned as calldata), then call hire again with the resulting sessionIds.
// TODO(contracts): send via the hirer's Bloxchain governed account through the relayer once that path exists.
func hire(ctx context.Context, in HireIn) (any, error) {
	if len(in.Agents) == 0 {
		return nil, errors.New("agents required")
	}
	if in.Hours == 0 {
		in.Hours = 1
	}
	var health struct{ Billing bool }
	if err := call(ctx, "GET", "/health", "", nil, &health); err != nil {
		return nil, err
	}
	items := []map[string]any{}
	if health.Billing && len(in.SessionIDs) == 0 {
		var dep struct{ Billing, Usdc common.Address }
		b, err := os.ReadFile(chain.Env("DEPLOYMENTS", "contracts/deployments/anvil.json"))
		if err != nil {
			return nil, err
		}
		json.Unmarshal(b, &dep)
		var agents []struct {
			AgentID      int64
			PricePerHour string
		}
		if err := call(ctx, "GET", "/hosted-agents", "", nil, &agents); err != nil {
			return nil, err
		}
		txs := []map[string]string{}
		for _, a := range in.Agents {
			price := new(big.Int)
			for _, h := range agents {
				if h.AgentID == a.AgentID {
					price.SetString(h.PricePerHour, 10)
				}
			}
			approve, _ := hireABI.Pack("approve", dep.Billing, new(big.Int).Mul(price, big.NewInt(int64(in.Hours))))
			open, _ := hireABI.Pack("open", big.NewInt(a.AgentID), in.Hours)
			txs = append(txs, map[string]string{"to": dep.Usdc.Hex(), "data": hexutil.Encode(approve)},
				map[string]string{"to": dep.Billing.Hex(), "data": hexutil.Encode(open)})
		}
		return map[string]any{"needsSignature": true, "txs": txs,
			"next": "send these from the hirer wallet, then call hire again with sessionIds from the SessionOpened events"}, nil
	}
	if len(in.SessionIDs) > 0 && len(in.SessionIDs) != len(in.Agents) {
		return nil, errors.New("sessionIds must match agents")
	}
	for i, a := range in.Agents {
		it := map[string]any{"agentId": a.AgentID, "env": a.Env}
		if len(in.SessionIDs) > 0 {
			it["sessionId"] = in.SessionIDs[i]
		}
		items = append(items, it)
	}
	return authed(ctx, "POST", "/sessions", map[string]any{"sessions": items})
}

type IDIn struct {
	SessionID int64 `json:"sessionId"`
}

func main() {
	k, err := crypto.HexToECDSA(strings.TrimPrefix(os.Getenv("HIRER_KEY"), "0x"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "HIRER_KEY (hex private key of the hirer) required")
		os.Exit(1)
	}
	key = k
	s := mcp.NewServer(&mcp.Implementation{Name: "paycall", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "list_agents", Description: "Hosted agents you can hire: agentId, name, image, pricePerHour (USDC 6dp), hirerEnvKeys"},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			var out any
			return nil, out, call(ctx, "GET", "/hosted-agents", "", nil, &out)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "hire", Description: "Hire hosted agents: each gets its own sandbox; returns sessions (status provisioning, ready in a few minutes) or calldata to sign when billing is onchain"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in HireIn) (*mcp.CallToolResult, any, error) {
			out, err := hire(ctx, in)
			return nil, out, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "sessions", Description: "Your sessions: id, agentId, status (provisioning|running|stopping|closed|failed), gatewayUrl, charged"},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			out, err := authed(ctx, "GET", "/sessions", nil)
			return nil, out, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "send_message", Description: "Send a text message to a running session's agent over A2A; returns its reply"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
			SessionID int64  `json:"sessionId"`
			Text      string `json:"text"`
		}) (*mcp.CallToolResult, any, error) {
			out, err := sendMessage(ctx, in.SessionID, in.Text)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out}}}, nil, err
		})
	mcp.AddTool(s, &mcp.Tool{Name: "stop", Description: "Stop a session: deletes the sandbox, final charge, refunds unused escrow"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in IDIn) (*mcp.CallToolResult, any, error) {
			out, err := authed(ctx, "POST", fmt.Sprintf("/sessions/%d/stop", in.SessionID), nil)
			return nil, out, err
		})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
