import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useTicks } from "./use-ticks";

describe("useTicks", () => {
  it("keeps the latest px per asset with change direction", async () => {
    const { result } = renderHook(() => useTicks(["HBAR", "NVDA"]));
    await waitFor(() => expect(Object.keys(result.current)).toEqual(expect.arrayContaining(["HBAR", "NVDA"])));
    expect(Number(result.current.HBAR.px)).toBeGreaterThan(0);
    expect(["up", "down", "flat"]).toContain(result.current.HBAR.dir);
  });

  it("does not open a stream with no assets", () => {
    const { result } = renderHook(() => useTicks([]));
    expect(result.current).toEqual({});
  });
});
