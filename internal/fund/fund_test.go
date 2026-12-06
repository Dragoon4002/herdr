package fund

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestRescale(t *testing.T) {
	cases := []struct {
		units    string
		from, to uint8
		want     string
	}{
		{"1500000", 6, 18, "1500000000000000000"},
		{"1500000000000000001", 18, 6, "1500000"},
		{"42", 6, 6, "42"},
		{"999", 18, 6, "0"},
	}
	for _, c := range cases {
		in, _ := new(big.Int).SetString(c.units, 10)
		if got := Rescale(in, c.from, c.to).String(); got != c.want {
			t.Errorf("%s %d→%d: got %s want %s", c.units, c.from, c.to, got, c.want)
		}
	}
}

func TestDecisionIDIsKeccakOfID(t *testing.T) {
	if DecisionID("").Hex() != "0xc5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470" {
		t.Fatalf("empty vector %s", DecisionID("").Hex())
	}
	if DecisionID("42") != crypto.Keccak256Hash([]byte("42")) || DecisionID("42") == DecisionID("43") {
		t.Fatal("decision id hash")
	}
}

func TestGasLimitAddsTwentyPercent(t *testing.T) {
	if GasLimit(100_000) != 120_000 {
		t.Fatalf("got %d", GasLimit(100_000))
	}
}

func TestParseKeyAcceptsRawAndDER(t *testing.T) {
	key, _ := crypto.GenerateKey()
	raw := crypto.FromECDSA(key)
	want := crypto.PubkeyToAddress(key.PublicKey)
	for _, in := range []string{"0x" + hexOf(raw), "3030020100300706052b8104000a04220420" + hexOf(raw)} {
		got, err := parseKey(in)
		if err != nil || crypto.PubkeyToAddress(got.PublicKey) != want {
			t.Fatalf("parse %v", err)
		}
	}
	if _, err := parseKey("nothex"); err != ErrInvalidKey {
		t.Fatalf("err %v", err)
	}
}

func TestDeploymentsFallBackToFixture(t *testing.T) {
	d, found, err := LoadDeployments(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || found || len(d.Tokens) != 13 || d.ChainID != TESTNET_CHAIN_ID {
		t.Fatalf("fixture %v %v %d", err, found, len(d.Tokens))
	}
	path := filepath.Join(t.TempDir(), "testnet.json")
	body := `{"chainId":296,"venue":"0x00000000000000000000000000000000000000aa","tokens":[{"symbol":"hUSDC","address":"0x00000000000000000000000000000000000000Bb","decimals":6}]}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	d, found, err = LoadDeployments(path)
	tok, ok := d.TokenAt("0x00000000000000000000000000000000000000bb")
	if err != nil || !found || !ok || tok.Decimals != 6 {
		t.Fatalf("loaded %+v %v %v", d, found, err)
	}
}

func TestPendingAny(t *testing.T) {
	if NewPending(big.NewInt(0), big.NewInt(0), 0).Any() {
		t.Fatal("empty is pending")
	}
	p := NewPending(big.NewInt(2_500_000), big.NewInt(0), 1)
	if !p.Any() || p.DepositUSDC != "2.5" {
		t.Fatalf("%+v", p)
	}
}

func TestABIHasEveryCall(t *testing.T) {
	for _, m := range []string{"trade", "settle", "createFund", "investors", "setInvestor", "funds", "quote", "price", "holdings", "pendingTotals"} {
		if _, ok := ABI.Methods[m]; !ok {
			t.Errorf("missing %s", m)
		}
	}
	if ABI.Methods["trade"].Sig != "trade(address,address,uint256,uint256,bytes32)" {
		t.Fatal(ABI.Methods["trade"].Sig)
	}
}

// The hand-written ABI must match what forge compiled, or calls revert on-chain only.
func TestABIMatchesCompiledContracts(t *testing.T) {
	compiled := map[string]bool{}
	for _, name := range []string{"FundVault", "FundFactory", "HerdrVenue", "PriceOracle"} {
		raw, err := os.ReadFile("../../contracts/abi/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := abi.JSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range parsed.Methods {
			compiled[m.Sig] = true
		}
		for _, e := range parsed.Events {
			compiled[e.Sig] = true
		}
	}
	for _, m := range ABI.Methods {
		if !compiled[m.Sig] {
			t.Errorf("method %s not in compiled ABI", m.Sig)
		}
	}
	for _, e := range ABI.Events {
		if !compiled[e.Sig] {
			t.Errorf("event %s not in compiled ABI", e.Sig)
		}
	}
}

func TestFindEventDecodesTraded(t *testing.T) {
	ev := ABI.Events["Traded"]
	data, err := ev.Inputs.NonIndexed().Pack(common.Address{1}, common.Address{2}, big.NewInt(1000), big.NewInt(739))
	if err != nil {
		t.Fatal(err)
	}
	receipt := &types.Receipt{Logs: []*types.Log{{Topics: []common.Hash{ev.ID, DecisionID("7")}, Data: data}}}
	fields, err := findEvent(receipt, "Traded")
	if err != nil || fields[3].(*big.Int).Int64() != 739 {
		t.Fatalf("fields %v %v", fields, err)
	}
	if _, err := findEvent(receipt, "Settled"); err == nil {
		t.Fatal("missing event found")
	}
}

func hexOf(b []byte) string { return hex.EncodeToString(b) }
