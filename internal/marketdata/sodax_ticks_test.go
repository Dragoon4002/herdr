package marketdata

import (
	"context"
	"math/big"
	"testing"
)

func TestSodaxTicksPriceStocksFromUSDCQuote(t *testing.T) {
	catalog, _, pool := newCatalogFixture(t)
	ctx := context.Background()
	if err := catalog.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	src := SodaxTicks{Sodax: catalog.Sodax, DB: pool, Limiter: catalog.Limiter}
	ticks, err := src.Ticks(ctx, []string{"NVDA", "NOPE"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ticks) != 1 || ticks[0].Asset != "NVDA" || ticks[0].Venue != VenueSodax {
		t.Fatalf("ticks = %+v", ticks)
	}
	nvda, _ := findToken(ctx, pool, "NVDA")
	out := new(big.Rat).SetFrac(big.NewInt(12345), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(nvda.Decimals)), nil))
	want := decimalString(new(big.Rat).Quo(big.NewRat(STOCK_PROBE_USD, 1), out))
	if ticks[0].Px != want {
		t.Fatalf("px = %s, want %s", ticks[0].Px, want)
	}
}
