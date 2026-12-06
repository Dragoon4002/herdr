import { describe, expect, it } from "vitest";
import { toFund, toFundSummaries, toHTokens, toSettle } from "./normalize";

describe("normalize", () => {
  it("maps the executor's snake_case fund and drops empty holdings", () => {
    const fund = toFund({
      vault: "0xv", nav_usd: "5000", share_price_usd: "1", decisionsTopic: "0.0.9",
      pending: { deposit_usdc: "10", redeem_shares: "0", investors: 1 },
      holdings: [
        { symbol: "hUSDC", amount: "4000", value_usd: "4000" },
        { symbol: "hNVDA", amount: "7.4", value_usd: "1000" },
        { symbol: "hBTC", amount: "0", value_usd: "0" },
      ],
    });
    expect(fund.navUsd).toBe(5000);
    expect(fund.pending.depositUsdc).toBe(10);
    expect(fund.holdings.map((h) => h.symbol)).toEqual(["hUSDC", "hNVDA"]);
    expect(fund.holdings[1].weight).toBeCloseTo(0.2);
  });

  it("uses the explorer root from vault_url, not the vault page", () => {
    const fund = toFund({ vault: "0xv", vault_url: "https://hashscan.io/testnet/contract/0xv" });
    expect(fund.hashscan).toBe("https://hashscan.io/testnet");
  });

  it("accepts list and wrapped shapes", () => {
    expect(toFundSummaries({ funds: ["0x1234567890"] })[0].vault).toBe("0x1234567890");
    expect(toHTokens({ tokens: [{ symbol: "hBTC" }] })[0].symbol).toBe("hBTC");
    expect(toSettle({ tx_hash: "0xabc" }).tx).toBe("0xabc");
  });
});
