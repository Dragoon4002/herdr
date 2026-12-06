"use client";

import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { keys } from "@/lib/api/queries";
import type { Fund, HToken, Portfolio, Price, Tick } from "@/lib/api/types";
import { fromUnits } from "@/lib/format";
import { useSSE } from "./use-sse";

const STREAM_PATH = `/stream?channels=${encodeURIComponent("tick.*")}`;

export function withPrice(prev: Price | undefined, tick: Tick): Price {
  return { ...(prev ?? { asset: tick.asset, venue: tick.venue, source: tick.venue }), px: tick.px, ts: tick.ts, stale: false };
}

export function withTokenPrice(list: HToken[] | undefined, tick: Tick): HToken[] | undefined {
  return list?.map((t) => (t.symbol === tick.asset ? { ...t, price: tick.px, stale: false } : t));
}

// Equity moves by the position's revaluation only, so cash stays exactly as the executor computed it.
export function withPositionPrice(p: Portfolio | undefined, tick: Tick): Portfolio | undefined {
  const pos = p?.positions.find((x) => x.asset === tick.asset);
  if (!p || !pos) return p;
  const qty = Number(fromUnits(pos.qty, pos.decimals));
  const px = Number(tick.px);
  const positions = p.positions.map((x) => (x === pos ? { ...x, px: tick.px, pnl: String(qty * (px - Number(x.avg_cost))) } : x));
  return { ...p, positions, equity: String(Number(p.equity) + qty * (px - Number(pos.px))) };
}

export function withHoldingPrice(fund: Fund | null | undefined, tick: Tick): Fund | null | undefined {
  if (!fund?.holdings.some((h) => h.symbol === tick.asset)) return fund;
  const holdings = fund.holdings.map((h) => (h.symbol === tick.asset ? { ...h, valueUsd: String(Number(h.balance) * Number(tick.px)) } : h));
  return { ...fund, holdings };
}

// The markets list links h-tokens by bare symbol, so its asset page reads the bare price key.
function applyTick(qc: QueryClient, tick: Tick) {
  qc.setQueryData<Price>(["price", tick.asset], (prev) => withPrice(prev, tick));
  const bare = /^h[A-Z]/.test(tick.asset) ? tick.asset.slice(1) : null;
  if (bare && qc.getQueryData(["price", bare])) qc.setQueryData<Price>(["price", bare], (prev) => withPrice(prev, tick));
  qc.setQueryData<HToken[]>(["htokens"], (list) => withTokenPrice(list, tick));
  qc.setQueriesData<Portfolio>({ queryKey: keys.portfolio }, (p) => withPositionPrice(p, tick));
  qc.setQueryData<Fund | null>(keys.fund, (fund) => withHoldingPrice(fund, tick));
}

export function useLiveTicks() {
  const qc = useQueryClient();
  useSSE("marketdata", STREAM_PATH, (m) => {
    if (m.event === "tick") applyTick(qc, JSON.parse(m.data) as Tick);
  });
}
