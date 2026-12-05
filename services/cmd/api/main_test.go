package main

import (
	"encoding/json"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"

	"paycall/services/chain"
)

func TestPlain(t *testing.T) {
	ty := func(s string) abi.Type { return must(abi.NewType(s, "", nil)) }
	addr := common.HexToAddress("0x23618e81e3f5cdf7f54c3d65f7fbc0abf5b21e8f")
	for _, c := range []struct {
		typ  string
		in   any
		want string
	}{
		{"uint256", big.NewInt(1000000), `"1000000"`},
		{"uint64", uint64(86400), `"86400"`},
		{"uint8", uint8(80), `80`},
		{"uint8[]", []uint8{80, 70}, `[80,70]`}, // not base64
		{"uint16[]", []uint16{5000, 5000}, `[5000,5000]`},
		{"uint256[]", []*big.Int{big.NewInt(1), big.NewInt(2)}, `["1","2"]`},
		{"address", addr, `"0x23618e81E3f5cdF7f54C3d65f7FBc0aBf5B21E8f"`},
		{"address[]", []common.Address{addr}, `["0x23618e81E3f5cdF7f54C3d65f7FBc0aBf5B21E8f"]`},
		{"bytes32", [32]byte{1}, `"0x0100000000000000000000000000000000000000000000000000000000000000"`},
		{"string", common.Hash{2}, `"0x0200000000000000000000000000000000000000000000000000000000000000"`}, // indexed string topic
		{"string", "a2a", `"a2a"`},
		{"bool", true, `true`},
	} {
		if got := string(must(json.Marshal(plain(ty(c.typ), c.in)))); got != c.want {
			t.Errorf("%s %v: got %s want %s", c.typ, c.in, got, c.want)
		}
	}
	if chain.Namehash("eth").Hex() != "0x93cdeb708b7545dc668eb9280176169d1c33cfd8ed6f04690a0bcc88a93fc4ae" {
		t.Error("namehash")
	}
	if string(chain.DNSEncode("a.eth")) != "\x01a\x03eth\x00" {
		t.Error("dns")
	}
}
