import { describe, expect, it } from "vitest";
import { personaOf } from "./agent-avatar";

describe("personaOf", () => {
  it("gives every committee role its own avatar", () => {
    const roles = ["technical", "news", "bull", "bear", "trader", "pm", "risk_aggressive", "risk_neutral", "legend_buffett"];
    const initials = roles.map((r) => personaOf(r).initials);
    expect(new Set(initials).size).toBe(roles.length);
  });

  it("falls back for unknown agents", () => {
    expect(personaOf("mystery").initials).toBe("AI");
  });
});
