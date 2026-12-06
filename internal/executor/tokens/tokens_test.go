package tokens

import (
	"context"
	"testing"

	"github.com/snehendu098/herdr/internal/executor/exectest"
)

func TestEntityAddress(t *testing.T) {
	got, err := EntityAddress("0.0.3949434")
	if err != nil || got != "0x00000000000000000000000000000000003c437a" {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := EntityAddress("1.2.3"); err == nil {
		t.Fatal("accepted non-zero shard")
	}
}

func TestLoadMergesCatalog(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO market.sodax_tokens (symbol, name, kind, token_id, evm_address, decimals)
		VALUES ('NVDA', 'Nvidia', 'stock', '0.0.10839711', '0x0000000000000000000000000000000000a5659f', 8)`)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Load(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if r["NVDA"].Decimals != 8 || r["USDC"].TokenID != "0.0.456858" || !r["HBAR"].Native() {
		t.Fatalf("registry %+v", r)
	}
}

func TestLoadKeepsHardcodedLegs(t *testing.T) {
	pool := exectest.Pool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `INSERT INTO market.sodax_tokens (symbol, name, kind, token_id, evm_address, decimals)
		VALUES ('USDC', 'Fake', 'stable', '0.0.666', '0x000000000000000000000000000000000000029a', 18)`)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Load(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if u := r["USDC"]; u.TokenID != "0.0.456858" || u.Decimals != 6 {
		t.Fatalf("catalog overrode USDC: %+v", u)
	}
}
