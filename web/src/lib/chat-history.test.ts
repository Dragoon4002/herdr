import { describe, expect, it } from "vitest";
import { turnsFromHistory, type StoredMessage } from "./chat-history";

const msg = (id: number, role: string, parts: object[]): StoredMessage => ({ id, content: { Content: { role, parts } } });

describe("turnsFromHistory", () => {
  it("rebuilds exchanges with tools, failures and verdicts", () => {
    const turns = turnsFromHistory([
      msg(1, "user", [{ text: "Run ETH" }]),
      msg(2, "model", [{ functionCall: { id: "a", name: "committee_run" } }, { functionCall: { id: "b", name: "forecast_run" } }]),
      msg(3, "user", [{ functionResponse: { id: "a", name: "committee_run", response: { card: { verdict: "Buy" } } } }, { functionResponse: { id: "b", name: "forecast_run", response: { error: "x" } } }]),
      msg(4, "model", [{ text: "Buy ETH." }]),
    ]);
    expect(turns.map((t) => t.role)).toEqual(["user", "assistant"]);
    expect(turns[1]).toMatchObject({ text: "Buy ETH.", verdict: { verdict: "Buy" } });
    expect(turns[1].tools.map((t) => t.status)).toEqual(["done", "error"]);
  });

  it("keeps forecast results so the chat can chart them", () => {
    const turns = turnsFromHistory([
      msg(1, "user", [{ text: "Forecast BTC" }]),
      msg(2, "model", [{ functionCall: { id: "f", name: "forecast_run", args: { asset: "BTC" } } }]),
      msg(3, "user", [{ functionResponse: { id: "f", name: "forecast_run", response: { p_up: 0.7, end_p50: "1" } } }]),
    ]);
    expect(turns[1].tools[0]).toMatchObject({ args: { asset: "BTC" }, result: { p_up: 0.7 } });
  });
});
