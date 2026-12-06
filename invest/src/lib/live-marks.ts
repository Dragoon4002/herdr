import { formatUnits } from "viem";
import { deployments } from "@/config/chain";
import type { Fund } from "./reads";
import { usdFromE8 } from "./format";

export const HYPERLIQUID_WS = "wss://api.hyperliquid.xyz/ws";

export type LiveMark = {
  symbol: string;
  px: number | undefined;
  valueUsd: number;
  oracleUsd: number;
};

export const sourceOf = (symbol: string) => deployments.tokens.find((t) => t.symbol === symbol)?.source ?? "";

// activeAssetCtx carries midPx, or only markPx when the book is empty.
export function parseMid(raw: string): { coin: string; px: number } | null {
  try {
    const msg = JSON.parse(raw);
    if (msg.channel !== "activeAssetCtx") return null;
    const px = Number(msg.data.ctx.midPx ?? msg.data.ctx.markPx);
    return px > 0 ? { coin: msg.data.coin, px } : null;
  } catch {
    return null;
  }
}

// A holding without a live price keeps its oracle value, so the estimate never drops an asset.
export function liveMarks(fund: Fund, mids: Record<string, number>): { marks: LiveMark[]; navEstimate: number } {
  const marks = fund.holdings.map((h) => {
    const oracleUsd = usdFromE8(h.valueUsd);
    const source = sourceOf(h.symbol);
    const px = source ? mids[source] : h.symbol === "hUSDC" ? 1 : undefined;
    const valueUsd = px === undefined ? oracleUsd : Number(formatUnits(h.balance, h.decimals)) * px;
    return { symbol: h.symbol, px, valueUsd, oracleUsd };
  });
  const drift = marks.reduce((s, m) => s + m.valueUsd - m.oracleUsd, 0);
  return { marks, navEstimate: usdFromE8(fund.navUsd) + drift };
}
