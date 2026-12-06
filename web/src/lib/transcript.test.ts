import { describe, expect, it } from "vitest";
import type { Decision } from "./api/types";
import { transcriptOf } from "./transcript";

const decision = {
  reports: [{ analyst: "Technical", summary: "RSI 30" }],
  legends: [{ legend: "buffett", signal: "bearish", confidence: 60, reasoning: "Pricey" }],
  debate: [
    { speaker: "Bull", round: 1, text: "Bounce" },
    { speaker: "Bear", round: 1, text: "Trap" },
    { speaker: "Aggressive risk", round: 2, text: "APPROVE" },
    { speaker: "Portfolio manager", round: 3, text: "Wait" },
  ],
  verdict: { verdict: "Hold", confidence: 70 },
} as unknown as Decision;

describe("transcriptOf", () => {
  it("orders the whole committee and names each speaker", () => {
    const msgs = transcriptOf(decision);
    expect(msgs.map((m) => m.agent)).toEqual(["technical", "legend_buffett", "bull", "bear", "risk_aggressive", "pm"]);
    expect(msgs.at(-1)?.text).toContain("**Hold**, 70% confident");
  });
});
