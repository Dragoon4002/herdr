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
  | { kind: "decision"; seq: number; at: string; decision: DecisionMsg; trade?: TradeMsg }
  | { kind: "trade"; seq: number; at: string; trade: TradeMsg }
  | { kind: "settle"; seq: number; at: string; settle: SettleMsg };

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
// A recreated fund with the same name reuses its decisions topic, so keep only this vault's messages.
export function buildTimeline(messages: MirrorMessage[], fund?: string): TimelineItem[] {
  const decoded = messages
    .map((m) => ({ seq: m.sequence_number, at: m.consensus_timestamp, msg: decodeMessage(m.message) }))
    .filter(({ msg }) => !fund || !msg || !("fund" in msg) || msg.fund.toLowerCase() === fund.toLowerCase());
  const decisionIds = new Set(decoded.flatMap(({ msg }) => (msg?.t === "decision" ? [msg.id] : [])));
  const tradesById = new Map(decoded.flatMap(({ msg }) => (msg?.t === "trade" ? [[msg.id, msg] as const] : [])));
  const items: TimelineItem[] = [];
  for (const { seq, at, msg } of decoded) {
    if (msg?.t === "decision") items.push({ kind: "decision", seq, at, decision: msg, trade: tradesById.get(msg.id) });
    else if (msg?.t === "trade" && !decisionIds.has(msg.id)) items.push({ kind: "trade", seq, at, trade: msg });
    else if (msg?.t === "settle") items.push({ kind: "settle", seq, at, settle: msg });
  }
  return items;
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
