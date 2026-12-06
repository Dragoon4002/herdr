import { describe, expect, it } from "vitest";
import { formatCountdown, formatPct, formatPrice, formatUsd, fromUnits, toUnits } from "./format";

describe("fromUnits", () => {
  it("scales smallest units by decimals", () => {
    expect(fromUnits("5000000", 6)).toBe("5");
    expect(fromUnits("123456789", 6)).toBe("123.456789");
    expect(fromUnits("1", 8)).toBe("0.00000001");
    expect(fromUnits("-2500000", 6)).toBe("-2.5");
    expect(fromUnits("0", 6)).toBe("0");
  });
});

describe("toUnits", () => {
  it("converts decimal string to smallest units without float error", () => {
    expect(toUnits("20.5", 6)).toBe("20500000");
    expect(toUnits("0.1", 18)).toBe("100000000000000000");
    expect(toUnits("7", 0)).toBe("7");
  });
  it("rejects precision beyond decimals and garbage", () => {
    expect(() => toUnits("1.1234567", 6)).toThrow();
    expect(() => toUnits("abc", 6)).toThrow();
  });
});

describe("display", () => {
  it("formats usd", () => {
    expect(formatUsd("1234.5")).toBe("$1,234.50");
    expect(formatUsd(-12)).toBe("-$12.00");
  });
  it("formats signed percent", () => {
    expect(formatPct(1.234)).toBe("+1.23%");
    expect(formatPct(-0.5)).toBe("-0.50%");
  });
  it("adapts price precision to magnitude", () => {
    expect(formatPrice("0.091234")).toBe("0.09123");
    expect(formatPrice("182.4")).toBe("182.40");
    expect(formatPrice("64231.9")).toBe("64,231.90");
  });
});

describe("formatCountdown", () => {
  it("shows minutes and seconds, and expired at zero", () => {
    expect(formatCountdown(14 * 60_000 + 5_000)).toBe("14:05");
    expect(formatCountdown(59_000)).toBe("0:59");
    expect(formatCountdown(0)).toBe("expired");
    expect(formatCountdown(-10)).toBe("expired");
  });
});
