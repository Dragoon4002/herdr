import { describe, expect, it } from "vitest";
import { forecastCone } from "./forecast-cone";

describe("forecastCone", () => {
  it("projects p5/p50/p95 from the last candle to the horizon", () => {
    const cone = forecastCone({ lastTs: "2026-12-06T12:00:00Z", last: "1.00", p5: "0.90", p50: "1.02", p95: "1.10", horizonHours: 24, steps: 4 });
    expect(cone.p50).toHaveLength(5);
    expect(cone.p50[0]).toEqual({ time: Date.parse("2026-12-06T12:00:00Z") / 1000, value: 1 });
    expect(cone.p50.at(-1)).toEqual({ time: Date.parse("2026-12-07T12:00:00Z") / 1000, value: 1.02 });
    expect(cone.p5.at(-1)?.value).toBeCloseTo(0.9);
    expect(cone.p95.at(-1)?.value).toBeCloseTo(1.1);
  });

  it("widens like a square-root fan, not a straight wedge", () => {
    const cone = forecastCone({ lastTs: "2026-12-06T12:00:00Z", last: "1", p5: "0.9", p50: "1", p95: "1.1", horizonHours: 24, steps: 4 });
    const halfway = cone.p95[2].value - 1;
    expect(halfway).toBeGreaterThan(0.05);
  });
});
