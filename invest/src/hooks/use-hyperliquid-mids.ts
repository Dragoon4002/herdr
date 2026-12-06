"use client";

import { useEffect, useState } from "react";
import { HYPERLIQUID_WS, parseMid } from "@/lib/live-marks";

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
