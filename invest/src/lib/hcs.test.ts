import { describe, expect, it } from "vitest";
import { buildTimeline, decodeMessage, latestPrices, parseUaid, profileTopicFromMemo, verdictTone, type MirrorMessage } from "./hcs";

const b64 = (o: unknown) => Buffer.from(typeof o === "string" ? o : JSON.stringify(o), "utf8").toString("base64");
const mm = (seq: number, o: unknown): MirrorMessage => ({ sequence_number: seq, consensus_timestamp: `${seq}.0`, message: b64(o) });

const decision = { t: "decision", v: 1, uaid: "uaid:x", fund: "0xf", id: "d1", asset: "hNVDA", verdict: "Buy", conf: 0.72, pUp: 0.71, summary: "Momentum — “strong”", ts: 1 };
const trade = { t: "trade", v: 1, fund: "0xf", id: "d1", in: "hUSDC", out: "hNVDA", amountIn: "1000", amountOut: "7.39", tx: "0xt", ts: 2 };
const settle = { t: "settle", v: 1, fund: "0xf", nav: "10234.55", share: "1.0234", deposits: 2, redemptions: 1, tx: "0xs", ts: 3 };

describe("decodeMessage", () => {
  it("decodes UTF-8 JSON", () => {
    expect(decodeMessage(b64(decision))).toMatchObject({ t: "decision", summary: "Momentum — “strong”" });
  });

  it("rejects garbage, unknown types and missing fields", () => {
    expect(decodeMessage(b64("not json"))).toBeNull();
    expect(decodeMessage("%%%")).toBeNull();
    expect(decodeMessage(b64({ t: "chat", ts: 1 }))).toBeNull();
    expect(decodeMessage(b64({ t: "trade", id: "x" }))).toBeNull();
  });
});

describe("buildTimeline", () => {
  it("nests trades under their decision and keeps settles", () => {
    const items = buildTimeline([mm(4, settle), mm(3, trade), mm(2, decision), mm(1, "junk")]);
    expect(items.map((i) => i.kind)).toEqual(["settle", "decision"]);
    expect(items[1]).toMatchObject({ kind: "decision", trade: { tx: "0xt" } });
  });

  it("shows an orphan trade on its own", () => {
    expect(buildTimeline([mm(1, trade)])).toEqual([{ kind: "trade", seq: 1, trade: expect.objectContaining({ id: "d1" }) }]);
  });
});

describe("latestPrices", () => {
  it("keeps the newest price per symbol", () => {
    const prices = latestPrices([
      mm(2, { t: "px", v: 1, src: "hyperliquid", ts: 20, px: { hNVDA: "136" } }),
      mm(1, { t: "px", v: 1, src: "hyperliquid", ts: 10, px: { hNVDA: "135", hBTC: "45000" } }),
    ]);
    expect(prices).toEqual({ hNVDA: { price: 136, ts: 20, tx: undefined }, hBTC: { price: 45000, ts: 10, tx: undefined } });
  });
});

describe("identity", () => {
  it("parses a UAID", () => {
    const u = parseUaid("uaid:aid:abc;uid=0xf;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:0.0.1234");
    expect(u).toMatchObject({ uid: "0xf", registry: "herdr", accountId: "0.0.1234" });
  });

  it("finds the HCS-11 profile topic in an account memo", () => {
    expect(profileTopicFromMemo("hcs-11:hcs://1/0.0.5555")).toBe("0.0.5555");
    expect(profileTopicFromMemo("hello")).toBeUndefined();
  });

  it("maps verdicts to tones", () => {
    expect(verdictTone("Strong Buy")).toBe("bull");
    expect(verdictTone("Sell")).toBe("bear");
    expect(verdictTone("Hold")).toBe("neutral");
  });
});
