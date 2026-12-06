export type DecisionMsg = {
  t: "decision"; uaid: string; fund: string; id: string; asset: string;
  verdict: string; conf: number; pUp?: number; summary: string; hash?: string; ts: number;
};
export type TradeMsg = { t: "trade"; fund: string; id: string; in: string; out: string; amountIn: string; amountOut: string; tx: string; ts: number };
export type SettleMsg = { t: "settle"; fund: string; nav: string; share: string; deposits: number; redemptions: number; tx: string; ts: number };
export type PriceMsg = { t: "px"; src: string; ts: number; px: Record<string, string>; tx?: string };
export type HcsMessage = DecisionMsg | TradeMsg | SettleMsg | PriceMsg;

export type MirrorMessage = { consensus_timestamp: string; message: string; sequence_number: number };

export type TimelineItem =
  | { kind: "decision"; seq: number; decision: DecisionMsg; trade?: TradeMsg }
  | { kind: "trade"; seq: number; trade: TradeMsg }
  | { kind: "settle"; seq: number; settle: SettleMsg };

const REQUIRED: Record<HcsMessage["t"], string[]> = {
  decision: ["id", "asset", "verdict", "summary", "ts"],
  trade: ["id", "in", "out", "amountIn", "amountOut", "tx", "ts"],
  settle: ["nav", "share", "tx", "ts"],
  px: ["px", "ts"],
};

export function decodeBase64Utf8(b64: string): string {
  const bin = atob(b64);
  const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}

export function decodeMessage(b64: string): HcsMessage | null {
  try {
    const parsed = JSON.parse(decodeBase64Utf8(b64)) as Record<string, unknown>;
    const fields = REQUIRED[parsed.t as HcsMessage["t"]];
    if (!fields || !fields.every((f) => parsed[f] !== undefined)) return null;
    return parsed as unknown as HcsMessage;
  } catch {
    return null;
  }
}

// Mirror returns newest first; a trade nests under the decision that caused it.
export function buildTimeline(messages: MirrorMessage[]): TimelineItem[] {
  const decoded = messages.map((m) => ({ seq: m.sequence_number, msg: decodeMessage(m.message) }));
  const decisionIds = new Set(decoded.flatMap(({ msg }) => (msg?.t === "decision" ? [msg.id] : [])));
  const tradesById = new Map(decoded.flatMap(({ msg }) => (msg?.t === "trade" ? [[msg.id, msg] as const] : [])));
  const items: TimelineItem[] = [];
  for (const { seq, msg } of decoded) {
    if (msg?.t === "decision") items.push({ kind: "decision", seq, decision: msg, trade: tradesById.get(msg.id) });
    else if (msg?.t === "trade" && !decisionIds.has(msg.id)) items.push({ kind: "trade", seq, trade: msg });
    else if (msg?.t === "settle") items.push({ kind: "settle", seq, settle: msg });
  }
  return items;
}

export type LatestPrice = { price: number; ts: number; tx?: string };

// Newest message wins per symbol; input is mirror order (newest first).
export function latestPrices(messages: MirrorMessage[]): Record<string, LatestPrice> {
  const out: Record<string, LatestPrice> = {};
  for (const m of messages) {
    const msg = decodeMessage(m.message);
    if (msg?.t !== "px") continue;
    for (const [symbol, px] of Object.entries(msg.px)) {
      if (!(symbol in out)) out[symbol] = { price: Number(px), ts: msg.ts, tx: msg.tx };
    }
  }
  return out;
}

export type Uaid = { raw: string; uid?: string; registry?: string; nativeId?: string; accountId?: string };

export function parseUaid(raw: string): Uaid {
  const params = Object.fromEntries(
    raw.split(";").slice(1).map((p) => p.split("=") as [string, string]),
  );
  const accountId = params.nativeId?.match(/(\d+\.\d+\.\d+)$/)?.[1];
  return { raw, uid: params.uid, registry: params.registry, nativeId: params.nativeId, accountId };
}

export function profileTopicFromMemo(memo: string): string | undefined {
  return memo.match(/hcs-11:hcs:\/\/\d+\/(\d+\.\d+\.\d+)/)?.[1];
}

export function verdictTone(verdict: string): "bull" | "bear" | "neutral" {
  const v = verdict.toLowerCase();
  if (v.includes("buy") || v.includes("long")) return "bull";
  if (v.includes("sell") || v.includes("short")) return "bear";
  return "neutral";
}
