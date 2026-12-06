import { describe, expect, it } from "vitest";
import type { HerdrEvent } from "./api/types";
import { isActive, latestRun, runFor, settle, stepLabel } from "./committee";

let nextId = 1;
const progress = (payload: Record<string, unknown>, ts = "2026-12-06T09:00:00Z"): HerdrEvent => ({
  id: nextId++,
  ts,
  source: "orchestrator",
  type: "committee.progress",
  severity: "info",
  payload: { asset: "HBAR", decision_id: 7, round: 0, summary: "", ...payload },
  cause_id: null,
  depth: 1,
});

const run = [
  progress({ stage: "start", status: "started" }),
  progress({ stage: "analysts", agent: "technical", status: "started" }),
  progress({ stage: "analysts", agent: "news", status: "started" }),
  progress({ stage: "analysts", agent: "technical", status: "done", summary: "RSI 28, oversold" }),
  progress({ stage: "debate", agent: "bull", round: 1, status: "started" }),
  progress({ stage: "debate", agent: "bull", round: 1, status: "done", summary: "Bounce likely" }),
];

describe("committee runs", () => {
  it("folds started and done events into one step per agent and round", () => {
    const r = runFor([...run].reverse(), 7)!;
    expect(r.state).toBe("running");
    expect(r.steps.map((s) => [s.agent, s.status])).toEqual([
      ["technical", "done"],
      ["news", "started"],
      ["bull", "done"],
    ]);
    expect(r.steps[0].summary).toBe("RSI 28, oversold");
  });

  it("ends on a verdict or a failure", () => {
    const done = runFor([...run, progress({ stage: "verdict", status: "done", summary: "Buy, 74% confident" })], 7)!;
    expect(done.state).toBe("done");
    expect(done.verdict).toBe("Buy, 74% confident");
    const failed = runFor([...run, progress({ stage: "failed", status: "done", summary: "groq down" })], 7)!;
    expect(failed.state).toBe("failed");
    expect(failed.error).toBe("groq down");
  });

  it("picks the newest run for an asset and ignores other events", () => {
    const other = progress({ stage: "start", status: "started", decision_id: 9, asset: "NVDA" });
    const newer = progress({ stage: "start", status: "started", decision_id: 8 });
    const noise = { ...progress({}), type: "order.filled" };
    expect(latestRun([...run, other, newer, noise], "HBAR")?.decisionId).toBe(8);
    expect(latestRun(run, "ETH")).toBeUndefined();
  });

  it("stops counting a run as active once it outlives the orchestrator timeout", () => {
    const r = runFor(run, 7)!;
    expect(isActive(r, Date.parse("2026-12-06T09:05:00Z"))).toBe(true);
    expect(isActive(r, Date.parse("2026-12-06T09:11:00Z"))).toBe(false);
  });

  it("trusts the stored decision when the stream missed the end of a run", () => {
    const running = runFor(run, 7)!;
    const decision = (state: "running" | "failed" | "done") => ({ state, verdict: { verdict: "Buy" as const, confidence: 74 } });
    expect(settle(running, decision("running")).state).toBe("running");
    expect(settle(running, decision("done"))).toMatchObject({ state: "done", verdict: "Buy, 74% confident" });
    expect(settle(running, decision("failed")).state).toBe("failed");
    expect(settle(running, undefined)).toBe(running);
  });

  it("names each step for people", () => {
    const label = (agent: string, round = 0) => stepLabel({ agent, round });
    expect(label("technical")).toBe("Technical analyst");
    expect(label("legend_buffett")).toBe("Buffett lens");
    expect(label("bear", 2)).toBe("Bear, round 2");
    expect(label("risk_conservative")).toBe("Conservative risk");
    expect(label("pm")).toBe("Portfolio manager");
  });
});
