import { describe, expect, it } from "vitest";
import { formatAmount, formatCountdown, formatSharePrice, formatSignedPercent, formatUsdE8, sanitizeAmount, sinceInception, shortAddress, timeAgo } from "./format";

describe("formatters", () => {
  it("formats 8-decimal USD", () => {
    expect(formatUsdE8(1_023_455_000_000n)).toBe("$10,234.55");
    expect(formatUsdE8(123_456_789_000_000_000n, { compact: true })).toBe("$1.23B");
    expect(formatSharePrice(102_340_000n)).toBe("$1.0234");
  });

  it("formats token amounts with sensible precision", () => {
    expect(formatAmount(10_000_000_000n, 6)).toBe("10,000");
    expect(formatAmount(7_390_000_000_000_000_000n, 18)).toBe("7.39");
    expect(formatAmount(1_234_567_000_000n, 18)).toBe("0.000001");
    expect(formatAmount(0n, 18)).toBe("0");
  });

  it("signs percentages", () => {
    expect(formatSignedPercent(0.0234)).toBe("+2.34%");
    expect(formatSignedPercent(-0.01)).toBe("−1.00%");
    expect(formatSignedPercent(0)).toBe("0.00%");
  });

  it("shortens addresses", () => {
    expect(shortAddress("0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133")).toBe("0x5262…9133");
  });

  it("counts down and ages", () => {
    expect(formatCountdown(3661)).toBe("01:01:01");
    expect(formatCountdown(-5)).toBe("00:00:00");
    expect(timeAgo(1000, 1_010_000)).toBe("just now");
    expect(timeAgo(1000, 1000_000 + 7200_000)).toBe("2 h ago");
  });

  it("sanitizes typed amounts", () => {
    expect(sanitizeAmount("1,000.5", 6)).toBe("1000.5");
    expect(sanitizeAmount("1.1234567", 6)).toBeNull();
    expect(sanitizeAmount("abc", 6)).toBeNull();
    expect(sanitizeAmount("", 6)).toBeNull();
  });
  it("rounds since-inception return to shown share-price precision", () => {
    expect(sinceInception(99_999_600n)).toBe(0);
    expect(sinceInception(101_230_000n)).toBeCloseTo(0.0123);
  });
});
