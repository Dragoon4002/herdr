import { describe, expect, it } from "vitest";
import type { HerdrEvent } from "./api/types";
import { describeEvent } from "./events";

const ev = (type: string, payload: Record<string, unknown>, severity: HerdrEvent["severity"] = "info"): HerdrEvent => ({
  id: 1,
  ts: "2026-12-06T12:00:00Z",
  source: "x",
  type,
  severity,
  payload,
  cause_id: null,
  depth: 0,
});

describe("describeEvent", () => {
  it("links fills to the decision that caused them", () => {
    const d = describeEvent(ev("order.filled", { asset: "HBAR", px: "0.2814", decision_id: 43 }));
    expect(d.title).toBe("Filled HBAR at 0.2814");
    expect(d.href).toBe("/decisions/43");
  });

  it("sends pending approvals to the queue", () => {
    const d = describeEvent(ev("approval.pending", { asset: "NVDA", approval_id: "apr_1" }, "warn"));
    expect(d.title).toMatch(/NVDA trade needs your approval/);
    expect(d.href).toBe("/approvals");
  });

  it("explains monitor fires and risk breaches", () => {
    expect(describeEvent(ev("monitor.fired", { asset: "HBAR", condition: "px < 0.27" })).title).toBe("Monitor fired on HBAR: px < 0.27");
    expect(describeEvent(ev("risk.breach", { check: "max_position", asset: "TSLA" }, "critical")).title).toBe("Risk gate blocked TSLA: max position");
  });

  it("falls back to the raw type", () => {
    expect(describeEvent(ev("weird.thing", {})).title).toBe("weird.thing");
  });
});
