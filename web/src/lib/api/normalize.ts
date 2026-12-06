import type { Fund, FundHolding, FundSummary, HToken } from "./types";

type Raw = Record<string, unknown>;
const pick = (r: Raw, camel: string, snake: string) => r[camel] ?? r[snake];

// The executor speaks snake_case; mocks and older shapes use camelCase. Accept both.
export function toFund(raw: Raw): Fund {
  const pending = (raw.pending ?? {}) as Raw;
  const nav = Number(pick(raw, "navUsd", "nav_usd") ?? 0);
  return {
    vault: String(raw.vault ?? ""),
    name: String(raw.name ?? ""),
    symbol: String(raw.symbol ?? ""),
    manager: String(raw.manager ?? ""),
    executor: String(raw.executor ?? ""),
    uaid: String(raw.uaid ?? ""),
    decisionsTopic: String(pick(raw, "decisionsTopic", "decisions_topic") ?? ""),
    navUsd: nav,
    sharePriceUsd: Number(pick(raw, "sharePriceUsd", "share_price_usd") ?? 0),
    paused: Boolean(raw.paused),
    holdings: toHoldings((raw.holdings ?? []) as Raw[], nav),
    pending: {
      depositUsdc: Number(pick(pending, "depositUsdc", "deposit_usdc") ?? 0),
      redeemShares: Number(pick(pending, "redeemShares", "redeem_shares") ?? 0),
      investors: Number(pending.investors ?? 0),
    },
    lastSettle: (pick(raw, "lastSettle", "last_settle") as Fund["lastSettle"]) ?? null,
    // vault_url is <explorer>/contract/<vault>; using it whole as the base nested every link under the vault and 404ed.
    hashscan: String(raw.hashscan ?? "") || String(raw.vault_url ?? "").replace(/\/contract\/[^/]*$/, ""),
  };
}

function toHoldings(rows: Raw[], nav: number): FundHolding[] {
  return rows
    .map((h) => {
      const valueUsd = Number(pick(h, "valueUsd", "value_usd") ?? 0);
      const weight = h.weight !== undefined ? Number(h.weight) : nav > 0 ? valueUsd / nav : 0;
      return { symbol: String(h.symbol), address: String(h.address ?? ""), balance: String(pick(h, "balance", "amount") ?? 0), valueUsd, weight };
    })
    .filter((h) => Number(h.balance) > 0);
}

export function toFundSummaries(raw: unknown): FundSummary[] {
  if (Array.isArray(raw)) return raw as FundSummary[];
  const funds = ((raw as Raw)?.funds ?? []) as string[];
  return funds.map((vault) => ({ vault, name: `${vault.slice(0, 6)}…${vault.slice(-4)}`, symbol: "", navUsd: 0 }));
}

export function toHTokens(raw: unknown): HToken[] {
  return Array.isArray(raw) ? (raw as HToken[]) : (((raw as Raw)?.tokens ?? []) as HToken[]);
}

export function toSettle(raw: Raw): { tx: string } {
  return { tx: String(pick(raw, "tx", "tx_hash") ?? "") };
}
