import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { parseSource } from "@/lib/sources";
import { renderWithClient } from "@/test/render";
import { DecisionDetail } from "./decision-detail";
import { DecisionsView } from "./decisions-view";

describe("parseSource", () => {
  it("labels every decision source", () => {
    expect(parseSource("rule:mon_hbar_dip")).toEqual({ kind: "rule", label: "Monitor mon_hbar_dip" });
    expect(parseSource("agent:claude-code")).toEqual({ kind: "agent", label: "Agent claude-code" });
    expect(parseSource("committee").kind).toBe("committee");
  });
});

describe("DecisionsView", () => {
  it("lists runs and filters by source", async () => {
    const { user } = renderWithClient(<DecisionsView />);
    expect(await screen.findByRole("link", { name: /#42/ })).toHaveAttribute("href", "/decisions/42");
    await user.click(screen.getByRole("radio", { name: "Monitors" }));
    expect(screen.queryByRole("link", { name: /#42/ })).not.toBeInTheDocument();
    expect(screen.getAllByText(/Monitor mon_/).length).toBeGreaterThan(0);
  });
});

describe("DecisionDetail", () => {
  it("shows the debate, risk result and HashScan proof", async () => {
    renderWithClient(<DecisionDetail id="42" />);
    expect(await screen.findByRole("heading", { name: /Decision #42: NVDA/ })).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Committee conversation" })).toHaveTextContent(/Bull, round 1/);
    expect(screen.getByText("Passed every check")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /verify on hashscan/i })).toHaveAttribute("href", expect.stringContaining("hashscan.io/testnet/topic/"));
  });

  it("explains a risk-gate denial", async () => {
    renderWithClient(<DecisionDetail id="37" />);
    const gate = (await screen.findByText("Denied")).closest("section")!;
    expect(within(gate).getByRole("alert")).toHaveTextContent(/max position.*24%/);
  });

  it("reports a missing decision", async () => {
    renderWithClient(<DecisionDetail id="999" />);
    expect(await screen.findByRole("alert")).toHaveTextContent(/Decision 999 not found/);
  });
});
