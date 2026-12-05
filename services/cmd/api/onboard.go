package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"paycall/services/chain"
	"paycall/services/connectors"
)

var httpc = &http.Client{Timeout: 10 * time.Second}

func cardURL(u string) string {
	if strings.HasSuffix(u, ".json") {
		return u
	}
	return strings.TrimSuffix(u, "/") + "/.well-known/agent-card.json"
}

func cardConnectors(c *a2a.AgentCard) []string {
	for _, e := range c.Capabilities.Extensions {
		if e.URI != connectors.CardExtension {
			continue
		}
		ids, _ := e.Params["connectors"].([]any)
		s := make([]string, len(ids))
		for i, id := range ids {
			s[i] = fmt.Sprint(id)
		}
		return connectors.Parse(strings.Join(s, ","))
	}
	return []string{}
}

func sameSet(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(a, b)
}

// Fetch + check an A2A card the way the orchestrator and peers will use it.
// declared (ENS record or intended value), when non-nil, must equal the card's connectors.
func checkCard(ctx context.Context, rawURL string, declared []string) obj {
	problems := []string{}
	out := obj{"cardUrl": cardURL(rawURL)}
	finish := func() obj {
		out["ok"], out["problems"] = len(problems) == 0, problems
		return out
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", cardURL(rawURL), nil)
	res, err := httpc.Do(req)
	if err != nil {
		problems = append(problems, "card unreachable: "+err.Error())
		return finish()
	}
	defer res.Body.Close()
	var card a2a.AgentCard
	if res.StatusCode != 200 {
		problems = append(problems, fmt.Sprintf("card: HTTP %d", res.StatusCode))
		return finish()
	}
	if err := json.NewDecoder(res.Body).Decode(&card); err != nil {
		problems = append(problems, "card is not a valid A2A agent card: "+err.Error())
		return finish()
	}
	if card.Name == "" {
		problems = append(problems, "card: name missing")
	}
	var rpc *a2a.AgentInterface
	for _, i := range card.SupportedInterfaces {
		if i.ProtocolBinding == a2a.TransportProtocolJSONRPC {
			rpc = i
			break
		}
	}
	switch {
	case rpc == nil:
		problems = append(problems, "card: no JSONRPC entry in supportedInterfaces (A2A 1.x)")
	case !strings.HasPrefix(string(rpc.ProtocolVersion), "1."):
		problems = append(problems, fmt.Sprintf("card: protocolVersion %q, need 1.x", rpc.ProtocolVersion))
	default:
		out["url"], out["protocolVersion"] = rpc.URL, rpc.ProtocolVersion
		if err := probeRPC(ctx, rpc.URL); err != nil {
			problems = append(problems, "jsonrpc endpoint: "+err.Error())
		}
	}
	skills := []string{}
	for _, s := range card.Skills {
		skills = append(skills, s.ID)
	}
	cc := cardConnectors(&card)
	if err := connectors.Validate(cc); err != nil {
		problems = append(problems, "card: "+err.Error())
	}
	out["name"], out["description"], out["version"], out["skills"], out["connectors"] = card.Name, card.Description, card.Version, skills, cc
	if declared != nil {
		out["declaredConnectors"], out["connectorsMatch"] = declared, sameSet(declared, cc)
		if !sameSet(declared, cc) {
			problems = append(problems, fmt.Sprintf("connectors: declared %v, card advertises %v", declared, cc))
		}
	}
	return finish()
}

// any JSON-RPC 2.0 reply (an error for an unknown task is fine) proves the route is live
func probeRPC(ctx context.Context, url string) error {
	body := `{"jsonrpc":"2.0","id":1,"method":"GetTask","params":{"id":"paycall-onboarding-probe"}}`
	req, _ := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(body))
	req.Header.Set("content-type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	res, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var r struct{ JSONRPC string }
	if json.NewDecoder(res.Body).Decode(&r) != nil || r.JSONRPC != "2.0" {
		return fmt.Errorf("HTTP %d, not a JSON-RPC 2.0 reply", res.StatusCode)
	}
	return nil
}

func fullName(n string) string {
	if strings.Contains(n, ".") {
		return n
	}
	return n + ".agents." + chain.Parent
}

func validate(r *http.Request) (int, any) {
	var b struct {
		A2aURL     string    `json:"a2aUrl"`
		Name       string    `json:"name"`
		Connectors *[]string `json:"connectors"`
	}
	if decodeBody(r, &b) != nil || !strings.HasPrefix(b.A2aURL, "http") {
		return bad("need {a2aUrl, name?, connectors?}")
	}
	var declared []string
	if b.Connectors != nil {
		declared = connectors.Parse(strings.Join(*b.Connectors, ","))
	} else if b.Name != "" {
		declared = connectors.Parse(ensText(fullName(b.Name), "connectors"))
	}
	return 200, checkCard(r.Context(), b.A2aURL, declared)
}

func calldata(c chain.Contract, method string, args ...any) obj {
	return obj{"to": c.Addr.Hex(), "data": hexutil.Encode(must(c.ABI.Pack(method, args...))), "value": "0"}
}

var labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

func txRegisterAgent(r *http.Request) (int, any) {
	var b struct {
		Label, Symbol, Wallet, Runtime string
		A2aURL                         string `json:"a2aUrl"`
		Skills, Connectors             []string
	}
	if decodeBody(r, &b) != nil {
		return bad("need {label, symbol?, wallet, runtime, a2aUrl, skills[], connectors[]}")
	}
	if !labelRe.MatchString(b.Label) {
		return bad("label: lowercase a-z0-9-, 1-32 chars")
	}
	if !common.IsHexAddress(b.Wallet) || !common.IsHexAddress(b.Runtime) {
		return bad("wallet and runtime must be addresses")
	}
	if !strings.HasPrefix(b.A2aURL, "http") {
		return bad("a2aUrl must be an http(s) agent card URL")
	}
	conns := connectors.Parse(strings.Join(b.Connectors, ","))
	if err := connectors.Validate(conns); err != nil {
		return bad("%v", err)
	}
	name := fullName(b.Label)
	if must(chain.Read[*big.Int](chain.Registry, "agentOfNode", [32]byte(chain.Namehash(name)))).Sign() != 0 {
		return 409, obj{"error": name + " is taken"}
	}
	sym := b.Symbol
	if sym == "" {
		sym = strings.ToUpper(b.Label[:min(4, len(b.Label))])
	}
	out := obj{
		"name":          name,
		"registerAgent": calldata(chain.Registry, "registerAgent", b.Label, sym, common.HexToAddress(b.Wallet), common.HexToAddress(b.Runtime), cardURL(b.A2aURL), strings.Join(connectors.Parse(strings.Join(b.Skills, ",")), ",")),
	}
	if len(conns) > 0 {
		// the agent's resolver exists only after registration
		out["next"] = obj{"method": "POST", "path": "/tx/set-text", "body": obj{"name": name, "key": "connectors", "value": strings.Join(conns, ",")}}
	}
	return 200, out
}

var resolverABI = must(abi.JSON(strings.NewReader(`[{"name":"setText","type":"function","inputs":[{"type":"bytes"},{"type":"string"},{"type":"string"}],"outputs":[]}]`)))

// keys the agent owner + runtime key may write (EAC setter roles granted at registration)
var ownKeys = []string{"a2a", "skills", "version", "connectors"}

func txSetText(r *http.Request) (int, any) {
	var b struct{ Name, Key, Value string }
	if decodeBody(r, &b) != nil || b.Name == "" || !slices.Contains(ownKeys, b.Key) {
		return bad("need {name, key: %s, value}", strings.Join(ownKeys, "|"))
	}
	if b.Key == "connectors" {
		ids := connectors.Parse(b.Value)
		if err := connectors.Validate(ids); err != nil {
			return bad("%v", err)
		}
		b.Value = strings.Join(ids, ",")
	}
	node := [32]byte(chain.Namehash(fullName(b.Name)))
	res := must(chain.Read[common.Address](chain.Registry, "resolverOf", node))
	if res == (common.Address{}) {
		return 404, obj{"error": fullName(b.Name) + " not registered"}
	}
	dns := must(chain.Read[[]byte](chain.Registry, "dnsOf", node))
	return 200, obj{"to": res.Hex(), "data": hexutil.Encode(must(resolverABI.Pack("setText", dns, b.Key, b.Value))), "value": "0"}
}

func txCreateTask(r *http.Request) (int, any) {
	var b struct {
		Description string
		Connectors  []string
		Agents      []int64
		Bounty      string
	}
	if decodeBody(r, &b) != nil || strings.TrimSpace(b.Description) == "" {
		return bad("need {description, connectors[], agents[ids], bounty (USDC base units)}")
	}
	bounty, ok := new(big.Int).SetString(b.Bounty, 10)
	if !ok || bounty.Sign() <= 0 {
		return bad("bounty: positive integer string (USDC, 6 decimals)")
	}
	n := must(chain.Read[*big.Int](chain.Registry, "agentCount")).Int64()
	team := []*big.Int{}
	for i, id := range b.Agents {
		if id < 1 || id > n || slices.Contains(b.Agents[:i], id) {
			return bad("agents: unknown or duplicate id %d", id)
		}
		team = append(team, big.NewInt(id))
	}
	if len(team) == 0 {
		return bad("agents: at least one")
	}
	required := connectors.Parse(strings.Join(b.Connectors, ","))
	if err := connectors.Validate(required); err != nil {
		return bad("%v", err)
	}
	if missing := must(teamMissing(team, required)); len(missing) > 0 {
		return 400, obj{"error": "team cannot cover required connectors", "missing": missing}
	}
	spec := connectors.Spec(b.Description, required)
	h := crypto.Keccak256Hash([]byte(spec))
	return 200, obj{
		"spec": spec, "specHash": h.Hex(), "connectors": required,
		"approve":    calldata(chain.Usdc, "approve", chain.Escrow.Addr, bounty),
		"createTask": calldata(chain.Escrow, "createTask", bounty, [32]byte(h), team),
		"next":       obj{"method": "POST", "path": "/tasks/{id}/run", "body": obj{"spec": spec}, "id": "TaskCreated(id) from the createTask receipt"},
	}
}
