"use client";

import { useEffect, useState } from "react";
import { HYPERLIQUID_WS, liveMarks, parseMid, sourceOf } from "@/lib/live-marks";
import type { Fund } from "@/lib/reads";

const FLUSH_MS = 500;
const PING_MS = 30_000;
const RETRY_BASE_MS = 1_000;
const RETRY_MAX_MS = 30_000;

const subscribe = (coin: string) =>
  JSON.stringify({
    method: "subscribe",
    subscription: { type: "activeAssetCtx", coin },
  });

// Reconnects with backoff; Hyperliquid drops sockets silent for 60 s, hence the ping.
function openMidStream(coins: string[], onMid: (coin: string, px: number) => void): () => void {
  let ws: WebSocket | undefined;
  let retry: ReturnType<typeof setTimeout> | undefined;
  let attempt = 0;
  const connect = () => {
    ws = new WebSocket(HYPERLIQUID_WS);
    ws.onopen = () => ((attempt = 0), coins.forEach((coin) => ws?.send(subscribe(coin))));
    ws.onmessage = (e) => {
      const mid = parseMid(String(e.data));
      if (mid) onMid(mid.coin, mid.px);
    };
    ws.onclose = () => (retry = setTimeout(connect, Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** attempt++)));
  };
  const ping = setInterval(() => ws?.readyState === WebSocket.OPEN && ws.send(JSON.stringify({ method: "ping" })), PING_MS);
  connect();
  return () => {
    clearInterval(ping);
    clearTimeout(retry);
    if (ws) ws.onclose = null;
    ws?.close();
  };
}

// Mids arrive several times a second; renders are batched to one per flush.
export function useHyperliquidMids(coins: string[]): Record<string, number> {
  const [mids, setMids] = useState<Record<string, number>>({});
  const key = coins.toSorted().join(",");
  useEffect(() => {
    if (!key) return;
    let pending: Record<string, number> = {};
    const close = openMidStream(key.split(","), (coin, px) => (pending[coin] = px));
    const flush = setInterval(() => {
      if (!Object.keys(pending).length) return;
      const batch = pending;
      pending = {};
      setMids((prev) => ({ ...prev, ...batch }));
    }, FLUSH_MS);
    return () => (clearInterval(flush), close());
  }, [key]);
  return mids;
}

// Off-chain marks for every holding; the on-chain oracle is only needed at settlement.
export function useLiveFund(fund: Fund) {
  const sources = fund.holdings.filter((h) => h.balance > 0n).map((h) => sourceOf(h.symbol)).filter(Boolean);
  const mids = useHyperliquidMids(sources);
  const { marks, navEstimate } = liveMarks(fund, mids);
  const byPx = new Map(marks.map((m) => [m.symbol, m.valueUsd]));
  const holdings = fund.holdings.map((h) => ({ ...h, valueUsd: BigInt(Math.round((byPx.get(h.symbol) ?? 0) * 1e8)) }));
  // A cash-only fund needs no market prices, so it is live immediately.
  return { holdings, navUsd: navEstimate, live: sources.every((src) => src in mids) };
}
