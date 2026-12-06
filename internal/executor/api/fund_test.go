package api

import (
	"net/http"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/executor/fundlive/fundtest"
)

func fundServer(t *testing.T) (*HTTP, *fundtest.Chain, func(method, path, body, principal string) (int, map[string]any)) {
	srv, h := server(t)
	desk, chain, _ := fundtest.NewDesk(h.Engine.DB)
	h.Fund = desk
	return h, chain, func(method, path, body, principal string) (int, map[string]any) {
		return callAs(t, srv, method, path, body, principal)
	}
}

func TestFundMutationsAreHumanOnly(t *testing.T) {
	_, chain, do := fundServer(t)
	cases := []struct{ path, body string }{
		{"/fund", `{"name":"Alpha","symbol":"ALP"}`},
		{"/fund/settle", ``},
		{"/fund/active", `{"vault":"` + fundtest.VaultA.Hex() + `"}`},
	}
	for _, c := range cases {
		for _, p := range []string{"", "agent:x"} {
			if status, body := do(http.MethodPost, c.path, c.body, p); status != http.StatusForbidden || errCode(body) != "human_only" {
				t.Errorf("%s as %q: %d %v", c.path, p, status, body)
			}
		}
	}
	if len(chain.Created) != 0 || len(chain.Settled) != 0 {
		t.Fatal("non-human mutated the chain")
	}
}

func TestFundReadsAndCreate(t *testing.T) {
	h, chain, do := fundServer(t)
	if status, body := do(http.MethodGet, "/fund", "", ""); status != http.StatusOK || body["vault"] != "" || body["active"] != true {
		t.Fatalf("state %d %v", status, body)
	}
	status, body := do(http.MethodPost, "/fund", `{"name":"Herdr Alpha","symbol":"HALPHA","max_trade_bps":1500}`, PRINCIPAL_HUMAN)
	if status != http.StatusOK || body["vault"] != fundtest.VaultB.Hex() || chain.Created[0].MaxTradeBps != 1500 {
		t.Fatalf("create %d %v", status, body)
	}
	chain.Vaults = append(chain.Vaults, fundtest.VaultB)
	if status, body := do(http.MethodGet, "/funds", "", ""); status != http.StatusOK || body["active"] != fundtest.VaultB.Hex() {
		t.Fatalf("funds %d %v", status, body)
	}
	if saved, _ := h.Fund.Setting.FundVault(t.Context()); saved != fundtest.VaultB.Hex() {
		t.Fatalf("saved %q", saved)
	}
}

func TestFundValidation(t *testing.T) {
	_, _, do := fundServer(t)
	bad := []string{
		`{"name":"","symbol":"X"}`,
		`{"name":"A","symbol":"bad symbol!"}`,
		`{"name":"A","symbol":"A","max_trade_bps":0}`,
		`{"name":"A","symbol":"A","tvl_cap_usdc":"-5"}`,
		`{"name":"A","symbol":"A","allowed_assets":["hDOGE"]}`,
	}
	for _, body := range bad {
		if status, out := do(http.MethodPost, "/fund", body, PRINCIPAL_HUMAN); status != http.StatusBadRequest || errCode(out) != "invalid_fund" {
			t.Errorf("%s: %d %v", body, status, out)
		}
	}
	if status, out := do(http.MethodPost, "/fund", `{"name":"A","symbol":"A","extra":1}`, PRINCIPAL_HUMAN); status != http.StatusBadRequest {
		t.Errorf("unknown field: %d %v", status, out)
	}
	unknown := `{"vault":"` + common.HexToAddress("0xdead").Hex() + `"}`
	if status, out := do(http.MethodPost, "/fund/active", unknown, PRINCIPAL_HUMAN); status != http.StatusNotFound || errCode(out) != "fund_not_found" {
		t.Errorf("unknown vault: %d %v", status, out)
	}
}

func TestFundSettleNow(t *testing.T) {
	_, chain, do := fundServer(t)
	status, body := do(http.MethodPost, "/fund/settle", "", PRINCIPAL_HUMAN)
	if status != http.StatusOK || body["tx_hash"] != "0x5e77" || len(chain.Settled) != 1 {
		t.Fatalf("settle %d %v", status, body)
	}
}

func TestFundUnavailableWithoutDesk(t *testing.T) {
	srv, _ := server(t)
	if status, body := call(t, srv, http.MethodGet, "/fund", "", true); status != http.StatusConflict || errCode(body) != "fund_unavailable" {
		t.Fatalf("%d %v", status, body)
	}
}
