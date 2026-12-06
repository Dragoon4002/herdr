import { describe, expect, it } from "vitest";
import { zeroAddress } from "viem";
import { liveMarks, parseMid } from "./live-marks";
import type { Fund, Holding } from "./reads";

const holding = (symbol: string, balance: bigint, decimals: number, valueUsd: bigint): Holding => ({
  address: zeroAddress,
  symbol,
  decimals,
  kind: "crypto",
  balance,
  valueUsd,
});

describe("parseMid", () => {
  it("reads mid, falls back to mark, ignores other channels", () => {
    expect(parseMid(`{"channel":"activeAssetCtx","data":{"coin":"xyz:NVDA","ctx":{"midPx":"134.865","markPx":"134.87"}}}`)).toEqual({
      coin: "xyz:NVDA",
      px: 134.865,
    });
    expect(parseMid(`{"channel":"activeAssetCtx","data":{"coin":"BTC","ctx":{"midPx":null,"markPx":"45000"}}}`)).toEqual({ coin: "BTC", px: 45000 });
    expect(parseMid(`{"channel":"pong"}`)).toBeNull();
    expect(parseMid("nope")).toBeNull();
  });
});

describe("liveMarks", () => {
  it("revalues priced holdings and moves NAV by the drift only", () => {
    const fund = {
      navUsd: 1_200_000_000_00n,
      holdings: [holding("hUSDC", 700_000_000n, 6, 700_000_000_00n), holding("hBTC", 10n ** 16n, 18, 500_000_000_00n), holding("hNVDA", 10n ** 18n, 18, 0n)],
    } as Fund;
    const { marks, navEstimate } = liveMarks(fund, { BTC: 60_000 });
    expect(marks.map((m) => m.valueUsd)).toEqual([700, 600, 0]);
    expect(marks[2].px).toBeUndefined();
    expect(navEstimate).toBeCloseTo(1300);
  });
});
