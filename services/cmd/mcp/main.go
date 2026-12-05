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
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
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
	out := []string{}
	for _, p := range parts {
		if s := p.Text(); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		for _, p := range parts {
			if d := p.Data(); d != nil {
				j, _ := json.Marshal(d)
				out = append(out, string(j))
			}
		}
	}
	return strings.Join(out, "\n")
}

func sendMessage(ctx context.Context, id int64, msg string) (string, error) {
	hc := &http.Client{Transport: authTransport{ctx}, Timeout: 5 * time.Minute}
	return a2aSend(ctx, fmt.Sprintf("%s/sessions/%d/a2a%s", runner, id, cardPath), hc, msg)
}

// Reads only the JSON-RPC interface from the card: a2a-go's full card parser rejects some a2a-js cards
// (oneof securitySchemes serialized as {scheme: {$case}}).
func a2aSend(ctx context.Context, cardURL string, hc *http.Client, msg string) (string, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	if !strings.HasSuffix(cardURL, ".json") {
		cardURL = strings.TrimSuffix(cardURL, "/") + cardPath
	}
	cres, err := hc.Get(cardURL)
	if err != nil {
		return "", err
	}
	defer cres.Body.Close()
	var card struct{ SupportedInterfaces []*a2a.AgentInterface }
	if err := json.NewDecoder(cres.Body).Decode(&card); err != nil {
		return "", fmt.Errorf("card %s: %d %w", cardURL, cres.StatusCode, err)
	}
	c, err := a2aclient.NewFromEndpoints(ctx, card.SupportedInterfaces, a2aclient.WithJSONRPCTransport(hc))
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
{"name":"pricePerHour","type":"function","stateMutability":"view","inputs":[{"type":"uint256"}],"outputs":[{"type":"uint256"}]},
{"name":"open","type":"function","inputs":[{"type":"uint256"},{"type":"uint32"}],"outputs":[{"type":"uint256"}]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

var sessionOpened = crypto.Keccak256Hash([]byte("SessionOpened(uint256,uint256,address,uint256,uint32,uint256)"))

type HireIn struct {
	Agents []struct {
		AgentID int64             `json:"agentId"`
		Env     map[string]string `json:"env,omitempty" jsonschema:"hirer env; only the agent's hirerEnvKeys"`
	} `json:"agents"`
	Hours uint32 `json:"hours,omitempty" jsonschema:"max hours escrowed per agent (default 1)"`
}

// Onchain billing: HIRER_KEY's EOA approves USDC and calls Billing.open per agent, then hands the session ids to the runner.
// No Billing deployed: the runner allocates session ids.
// ponytail: plain EOA hirer; the governed-account path (Bloxchain meta-tx via relayer) is the web UI's, needs the TS SDK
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
	for _, a := range in.Agents {
		it := map[string]any{"agentId": a.AgentID, "env": a.Env}
		if health.Billing {
			id, err := openSession(a.AgentID, in.Hours)
			if err != nil {
				return nil, fmt.Errorf("agent %d: %w", a.AgentID, err)
			}
			it["sessionId"] = id
		}
		items = append(items, it)
	}
	return authed(ctx, "POST", "/sessions", map[string]any{"sessions": items})
}

func openSession(agentID int64, hours uint32) (int64, error) {
	if chain.Client == nil {
		b, err := os.ReadFile(chain.Env("DEPLOYMENTS", "contracts/deployments/anvil.json"))
		if err != nil {
			return 0, err
		}
		json.Unmarshal(b, &chain.Dep)
		json.Unmarshal(b, &dep)
		if chain.Client, err = ethclient.Dial(chain.Env("RPC_URL", "http://127.0.0.1:8545")); err != nil {
			return 0, err
		}
	}
	reg, bill, usdc := chain.Contract{Addr: chain.Dep.Registry, ABI: hireABI}, chain.Contract{Addr: dep.Billing, ABI: hireABI}, chain.Contract{Addr: chain.Dep.Usdc, ABI: hireABI}
	price, err := chain.Read[*big.Int](reg, "pricePerHour", big.NewInt(agentID))
	if err != nil {
		return 0, err
	}
	hexKey := hexutil.Encode(crypto.FromECDSA(key))
	if _, err := chain.Send(hexKey, usdc, "approve", dep.Billing, new(big.Int).Mul(price, big.NewInt(int64(hours)))); err != nil {
		return 0, err
	}
	h, err := chain.Send(hexKey, bill, "open", big.NewInt(agentID), hours)
	if err != nil {
		return 0, err
	}
	r, err := chain.Client.TransactionReceipt(context.Background(), h)
	if err != nil {
		return 0, err
	}
	for _, l := range r.Logs {
		if l.Address == dep.Billing && len(l.Topics) > 1 && l.Topics[0] == sessionOpened {
			return l.Topics[1].Big().Int64(), nil
		}
	}
	return 0, fmt.Errorf("no SessionOpened in %s", h.Hex())
}

var dep struct{ Billing common.Address }

// In-house platform assistant (A2A, INHOUSE_AGENT_URL = base or card URL).
func chat(ctx context.Context, msg string) (string, error) {
	u := os.Getenv("INHOUSE_AGENT_URL")
	if u == "" {
		return "", errors.New("INHOUSE_AGENT_URL not set")
	}
	return a2aSend(ctx, u, nil, msg)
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
	mcp.AddTool(s, &mcp.Tool{Name: "hire", Description: "Hire hosted agents: escrows price x hours in Billing (from HIRER_KEY), each agent gets its own sandbox; returns sessions (status provisioning, running in a few minutes)"},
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
	mcp.AddTool(s, &mcp.Tool{Name: "chat", Description: "Ask the Paycall platform assistant (finding agents, hiring, pricing, how things work)"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
			Text string `json:"text"`
		}) (*mcp.CallToolResult, any, error) {
			out, err := chat(ctx, in.Text)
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
