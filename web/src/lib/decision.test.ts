import { describe, expect, it } from "vitest";
import type { DecisionWire } from "./api/types";
import { toDecision } from "./decision";
import { transcriptOf } from "./transcript";

const committeeRun: DecisionWire = {
  id: 2,
  trigger: { type: "monitor.fired", event_id: 3, payload: { asset: "HBAR", monitor_id: 1 } },
  source: "rule:monitor:1",
  asset: "HBAR",
  verdict: "Sell",
  reports: {
    analysts: { technical: "Failed breakout under 0.05.", news: "Quiet tape." },
    trader: "Action: sell\nSize: $500",
    risk_team: { aggressive: "Approve.", conservative: "Half size." },
    pm: { verdict: "Sell", confidence: 60, stop: "0.0519", target: "0.0430", size_usd: "500", rationale: "Bearish structure.", bull_summary: "b", bear_summary: "s" },
    forecast: { p_up: 0.2 },
  },
  debate: [
    { round: 1, side: "bull", text: "Capitulation." },
    { round: 1, side: "bear", text: "Breakdown." },
  ],
  legends: [{ legend: "druckenmiller", signal: "bearish", confidence: 72, reasoning: "Liquidity." }],
  action: { type: "swap", venue: "saucerswap", asset_in: "HBAR", asset_out: "USDC", amount: "1", decimals: 8, source: "committee", p_up: "0.2" },
  risk_result: { result: "denied", order_id: 1, mode: "paper", risk: { passed: false, failed_check: "insufficient_balance", reason: "holding 0 HBAR", checks: [{ name: "insufficient_balance", passed: false, reason: "holding 0 HBAR" }] } },
  hcs: null,
  created_at: "2026-12-06T08:24:20Z",
};

describe("decision state", () => {
  it("is running until the committee fills the reserved row, and failed when it errored", () => {
    const reserved = { ...committeeRun, verdict: null, reports: null, debate: null, action: null, risk_result: null };
    expect(toDecision(reserved).state).toBe("running");
    expect(toDecision({ ...reserved, verdict: "Failed", reports: { reason: "groq down" } }).state).toBe("failed");
    expect(toDecision(committeeRun).state).toBe("done");
  });
});

describe("toDecision", () => {
  it("maps a stored committee run onto the decision page model", () => {
    const d = toDecision(committeeRun);
    expect(d.verdict).toMatchObject({ asset: "HBAR", verdict: "Sell", confidence: 60, p_up: 0.2, stop: "0.0519", target: "0.0430", decision_id: 2 });
    expect(d.reports).toEqual([
      { analyst: "Technical", summary: "Failed breakout under 0.05." },
      { analyst: "News", summary: "Quiet tape." },
    ]);
    expect(d.debate.map((t) => t.speaker)).toEqual(["Bull", "Bear", "Trader", "Aggressive risk", "Conservative risk", "Portfolio manager"]);
    expect(d.risk_result).toMatchObject({ passed: false, failed_check: "insufficient_balance" });
    expect(d.risk_result?.checks[0].detail).toBe("holding 0 HBAR");
    expect(d.trigger).toEqual({ type: "monitor.fired", event_id: 3 });
    expect(d.hcs).toEqual([]);
  });

  it("keeps a skipped run readable", () => {
    const d = toDecision({ ...committeeRun, verdict: "Skipped", reports: { reason: "p_up below threshold", forecast: { p_up: 0.2 } }, debate: null, legends: [], action: null, risk_result: null });
    expect(d.verdict.verdict).toBe("Skipped");
    expect(d.reports).toEqual([{ analyst: "Forecast filter", summary: "p_up below threshold" }]);
    expect(d.debate).toEqual([]);
    expect(d.risk_result).toBeNull();
  });

  it("surfaces an executor error as a failed gate", () => {
    expect(toDecision({ ...committeeRun, risk_result: { error: "executor down" } }).risk_result).toEqual({ passed: false, reason: "executor down", checks: [] });
  });

  it("reads a manager order as one manager turn, not an empty committee", () => {
    const d = toDecision({
      ...committeeRun,
      trigger: { type: "manual_order", source: "user" },
      source: "user",
      verdict: "Buy",
      reports: { pm: { verdict: "Buy", confidence: 0, stop: "1900", target: "", size_usd: "100", rationale: "Manager order: ETF flows", bull_summary: "", bear_summary: "" } },
      debate: null,
      legends: [],
      risk_result: null,
    });
    expect(d.verdict).toMatchObject({ manual: true, verdict: "Buy", size_usd: "100", stop: "1900" });
    expect(d.reports).toEqual([]);
    expect(d.debate).toEqual([{ speaker: "Manager", round: 0, text: "Manager order: ETF flows" }]);
    expect(transcriptOf(d).map((m) => [m.agent, m.title])).toEqual([["manager", "Manager order"]]);
  });
});
