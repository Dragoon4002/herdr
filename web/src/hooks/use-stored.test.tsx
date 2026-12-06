import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useStored } from "./use-stored";

describe("useStored", () => {
  it("returns the fallback, persists updates and shares them across hooks", () => {
    const a = renderHook(() => useStored("herdr.test", ["HBAR"]));
    const b = renderHook(() => useStored("herdr.test", ["HBAR"]));
    expect(a.result.current[0]).toEqual(["HBAR"]);

    act(() => a.result.current[1](["HBAR", "NVDA"]));
    expect(JSON.parse(localStorage.getItem("herdr.test")!)).toEqual(["HBAR", "NVDA"]);
    expect(b.result.current[0]).toEqual(["HBAR", "NVDA"]);
  });

  it("ignores corrupt values", () => {
    localStorage.setItem("herdr.bad", "{nope");
    const { result } = renderHook(() => useStored("herdr.bad", 3));
    expect(result.current[0]).toBe(3);
  });
});
