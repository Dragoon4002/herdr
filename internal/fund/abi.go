package fund

import (
	"encoding/json"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

// One ABI covers vault, factory, venue and oracle: none of the names collide.
var ABI = mustABI(
	view("name", nil, "string"), view("symbol", nil, "string"),
	view("manager", nil, "address"), view("executor", nil, "address"),
	view("uaid", nil, "string"), view("decisionsTopic", nil, "string"),
	view("paused", nil, "bool"), view("navUsd", nil, "uint256"), view("sharePriceUsd", nil, "uint256"),
	view("tvlCap", nil, "uint256"), view("maxTradeBps", nil, "uint16"),
	view("holdings", nil, "address[]", "uint256[]", "uint256[]"),
	view("pendingTotals", nil, "uint256", "uint256", "uint256"),
	view("investors", nil, "address[]"),
	write("setInvestor", []string{"address", "bool"}, nil),
	write("settle", nil, nil),
	write("trade", []string{"address", "address", "uint256", "uint256", "bytes32"}, []string{"uint256"}),
	write("createFund", []string{"string", "string", "address", "address[]", "uint256", "uint16", "string", "string"}, []string{"address"}),
	view("funds", nil, "address[]"),
	view("quote", []string{"address", "address", "uint256"}, "uint256"),
	view("price", []string{"address"}, "uint256", "uint256"),
	event("Traded", "bytes32 indexed", "address", "address", "uint256", "uint256"),
	event("Settled", "uint256", "uint256", "uint256", "uint256", "uint256"),
	event("FundCreated", "address indexed", "address indexed", "string", "string"),
)

func view(name string, inputs []string, outputs ...string) map[string]any {
	return entry("function", name, "view", inputs, outputs)
}

func write(name string, inputs, outputs []string) map[string]any {
	return entry("function", name, "nonpayable", inputs, outputs)
}

func event(name string, inputs ...string) map[string]any {
	return entry("event", name, "", inputs, nil)
}

func entry(kind, name, mutability string, inputs, outputs []string) map[string]any {
	return map[string]any{"type": kind, "name": name, "stateMutability": mutability,
		"inputs": params(inputs), "outputs": params(outputs)}
}

func params(types []string) []map[string]any {
	out := make([]map[string]any, len(types))
	for i, t := range types {
		typ, indexed := strings.CutSuffix(t, " indexed")
		out[i] = map[string]any{"type": typ, "name": "", "indexed": indexed}
	}
	return out
}

func mustABI(entries ...map[string]any) abi.ABI {
	raw, _ := json.Marshal(entries)
	parsed, err := abi.JSON(strings.NewReader(string(raw)))
	if err != nil {
		panic(err)
	}
	return parsed
}
