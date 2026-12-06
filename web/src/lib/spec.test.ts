import { describe, expect, it } from "vitest";
import { describeCondition, describeGroup, parseSpecJson } from "./spec";

describe("describeCondition", () => {
  it("renders comparison operators readably", () => {
    expect(describeCondition({ lt: ["rsi", 30] })).toBe("rsi < 30");
    expect(describeCondition({ gt: ["close", "ema"] })).toBe("close > ema");
    expect(describeCondition({ cross_above: ["ema_fast", "ema_slow"] })).toBe("ema_fast crosses above ema_slow");
    expect(describeCondition({ weird: 1 })).toBe('{"weird":1}');
  });
});

describe("describeGroup", () => {
  it("names all/any groups", () => {
    expect(describeGroup({ all: [{ lt: ["rsi", 30] }, { gt: ["close", "ema"] }] })).toEqual({ joiner: "all of", items: ["rsi < 30", "close > ema"] });
    expect(describeGroup({ any: [{ gt: ["rsi", 65] }], stop: "3%" })).toEqual({ joiner: "any of", items: ["rsi > 65"] });
  });
});

describe("parseSpecJson", () => {
  it("returns a spec or a readable error", () => {
    expect(parseSpecJson('{"assets":["HBAR"]}')).toEqual({ ok: true, spec: { assets: ["HBAR"] } });
    expect(parseSpecJson("{oops")).toMatchObject({ ok: false });
    expect(parseSpecJson("[]")).toEqual({ ok: false, error: "The spec must be a JSON object." });
  });
});
