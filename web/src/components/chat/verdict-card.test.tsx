import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Verdict } from "@/lib/api/types";
import { renderWithClient } from "@/test/render";
import { VerdictCard } from "./verdict-card";

const order: Verdict = {
  asset: "hETH", verdict: "Buy", confidence: 0, p_up: null, stop: "1900", target: "", legends: [],
  bull_summary: "", bear_summary: "", decision_id: 7, manual: true, size_usd: "100",
};

describe("VerdictCard", () => {
  it("labels a manager order as such, with its size instead of committee stats", () => {
    renderWithClient(<VerdictCard verdict={order} />);
    expect(screen.getByRole("article", { name: "Manager order on hETH: Buy" })).toBeInTheDocument();
    expect(screen.getByText("Size")).toBeInTheDocument();
    expect(screen.queryByText("Confidence")).not.toBeInTheDocument();
    expect(screen.queryByText("Kronos p(up)")).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: /view the order/i })).toHaveAttribute("href", "/decisions/7");
    expect(screen.queryByRole("note")).not.toBeInTheDocument();
  });

  it("warns when the order breaks a limit", () => {
    renderWithClient(<VerdictCard verdict={{ ...order, note: "$100 exceeds your $20 per-trade cap" }} />);
    expect(screen.getByRole("note")).toHaveTextContent("exceeds your $20 per-trade cap");
  });
});
