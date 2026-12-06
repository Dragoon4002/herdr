import { describe, expect, it } from "vitest";
import { safeExternalUrl } from "./safe-url";

describe("safeExternalUrl", () => {
  it("keeps http and https URLs", () => {
    expect(safeExternalUrl("https://hashscan.io/mainnet/topic/0.0.1")).toBe("https://hashscan.io/mainnet/topic/0.0.1");
    expect(safeExternalUrl("http://example.com/a")).toBe("http://example.com/a");
  });

  it("drops every other scheme, relative paths and junk", () => {
    for (const bad of ["javascript:alert(1)", " JaVaScRiPt:alert(1)", "data:text/html,hi", "vbscript:x", "/decisions/1", "//evil.com", "", null, undefined]) {
      expect(safeExternalUrl(bad)).toBeNull();
    }
  });
});
