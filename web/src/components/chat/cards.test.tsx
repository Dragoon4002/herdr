import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Action } from "@/lib/api/types";
import { NVDA_VERDICT } from "@/mocks/fixtures";
import { renderWithClient } from "@/test/render";
import { ProposalCard } from "./proposal-card";
import { VerdictCard } from "./verdict-card";

const action = (asset_out: string, amount: string): Action => ({
  type: "swap",
  venue: "saucerswap",
  asset_in: "USDC",
  asset_out,
  amount,
  decimals: 6,
  source: "user",
});

describe("VerdictCard", () => {
  it("shows rating, odds, levels and links to the debate", () => {
    renderWithClient(<VerdictCard verdict={NVDA_VERDICT} />);
    expect(screen.getByRole("article", { name: /verdict on NVDA: Overweight/ })).toBeInTheDocument();
    expect(screen.getByText("68%")).toBeInTheDocument();
    expect(screen.getByText("171.80")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /full debate/i })).toHaveAttribute("href", "/decisions/42");
  });

  it("reveals a legend's reasoning on press", async () => {
    const { user } = renderWithClient(<VerdictCard verdict={NVDA_VERDICT} />);
    const graham = screen.getByRole("button", { name: /Graham: bearish/ });
    await user.click(graham);
    expect(graham).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText(/No margin of safety/)).toBeInTheDocument();
  });
});

describe("ProposalCard", () => {
  it("executes a small trade", async () => {
    const { user } = renderWithClient(<ProposalCard proposal={{ action: action("HBAR", "20000000"), summary: "Buy $20 of HBAR" }} />);
    await user.click(screen.getByRole("button", { name: /approve and send/i }));
    expect(await screen.findByText(/Executed/)).toBeInTheDocument();
  });

  it("holds a large trade for approval", async () => {
    const { user } = renderWithClient(<ProposalCard proposal={{ action: action("NVDA", "25000000"), summary: "Buy $25 of NVDA" }} />);
    await user.click(screen.getByRole("button", { name: /approve and send/i }));
    expect(await screen.findByText(/Held for approval/)).toBeInTheDocument();
  });

  it("shows the risk gate denial and reason", async () => {
    const { user } = renderWithClient(<ProposalCard proposal={{ action: action("TSLA", "500000000"), summary: "Buy $500 of TSLA" }} />);
    await user.click(screen.getByRole("button", { name: /approve and send/i }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/Risk gate denied: max position/);
    expect(screen.getByText(/24% > 20%/)).toBeInTheDocument();
  });

  it("rejecting sends nothing", async () => {
    const { user } = renderWithClient(<ProposalCard proposal={{ action: action("HBAR", "20000000"), summary: "Buy $20 of HBAR" }} />);
    await user.click(screen.getByRole("button", { name: /reject/i }));
    expect(screen.getByText(/Nothing was sent/)).toBeInTheDocument();
  });
});
