package main

import (
	"context"
	"encoding/json"
	"math/big"
	"net/url"
	"slices"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"

	"paycall/services/chain"
	"paycall/services/db"
)

func TestAgentFilter(t *testing.T) {
	for _, c := range []struct {
		query, where string
		args         int
		err          bool
	}{
		{"", "true", 0, false},
		{"connector=github&connector=vercel", "true and connectors @> $1", 1, false},
		{"connector=github,notion&skill=writing&owner=0xabc", "true and connectors @> $1 and skills @> $2 and lower(owner) = lower($3)", 3, false},
		{"connector=fax", "", 0, true},
	} {
		q, _ := url.ParseQuery(c.query)
		where, args, err := agentFilter(q)
		if (err != nil) != c.err || where != c.where || len(args) != c.args {
			t.Errorf("%q: where=%q args=%v err=%v", c.query, where, args, err)
		}
	}
}

// integration: connector/skill/owner filters on real Postgres (skips without DATABASE_URL)
func TestAgentQuery(t *testing.T) {
	pool = db.Scratch(t)
	ctx := context.Background()
	if err := db.Migrate(ctx, pool, db.Migrations); err != nil {
		t.Fatal(err)
	}
	for i, a := range []struct {
		label, owner  string
		skills, conns []string
	}{
		{"researcher", "0xA1", []string{"research"}, []string{"web"}},
		{"analyst", "0xA2", []string{"analysis", "data"}, []string{"postgres", "google-drive"}},
		{"writer", "0xa2", []string{"writing"}, []string{"github", "notion"}},
	} {
		must(pool.Exec(ctx, `insert into agents (id, label, name, owner, wallet, runtime, token, pool_id, reputation, skills, connectors)
			values ($1, $2, $2, $3, '0x0', '0x0', '0x0', '0x0', 50, $4, $5)`, i+1, a.label, a.owner, a.skills, a.conns))
	}
	for query, want := range map[string][]string{
		"":                                  {"researcher", "analyst", "writer"},
		"connector=github":                  {"writer"},
		"connector=github&connector=notion": {"writer"},
		"connector=github,postgres":         {},
		"connector=postgres&skill=data":     {"analyst"},
		"owner=0xA2":                        {"analyst", "writer"},
	} {
		q, _ := url.ParseQuery(query)
		where, args, err := agentFilter(q)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, a := range agentRows(ctx, where, args...) {
			got = append(got, a["label"].(string))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v want %v", query, got, want)
		}
	}
}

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
