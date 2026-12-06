import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { StrategiesView } from "./strategies-view";
import { StrategyBuilder } from "./strategy-builder";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));

describe("StrategyBuilder", () => {
  it("turns plain English into rules, backtests, and starts in paper", async () => {
    const { user } = renderWithClient(<StrategyBuilder />);
    await user.click(screen.getByRole("button", { name: "Use an example" }));
    await user.click(screen.getByRole("button", { name: "Turn into rules" }));
    expect(await screen.findByText("rsi < 30")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Run backtest" }));
    expect(await screen.findByText("Sharpe", {}, { timeout: 4000 })).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Backtest warnings" })).toBeInTheDocument();

    const before = db.strategies.length;
    await user.click(screen.getByRole("button", { name: "Start in paper" }));
    await vi.waitFor(() => expect(db.strategies.length).toBe(before + 1));
  });

  it("shows draft validation errors and offers no backtest", async () => {
    const { user } = renderWithClient(<StrategyBuilder />);
    await user.type(screen.getByLabelText("Describe the strategy"), "nonsense");
    await user.click(screen.getByRole("button", { name: "Turn into rules" }));
    expect(await screen.findByText("entry needs a condition")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Run backtest" })).not.toBeInTheDocument();
  });

  it("sends python source with its metadata", async () => {
    const { user } = renderWithClient(<StrategyBuilder />);
    await user.click(screen.getByRole("tab", { name: "Python" }));
    await user.click(screen.getByRole("button", { name: "Use this" }));
    await user.click(screen.getByRole("button", { name: "Run backtest" }));
    expect(await screen.findByText("Sharpe", {}, { timeout: 4000 })).toBeInTheDocument();
  });

  it("rejects malformed JSON specs", async () => {
    const { user } = renderWithClient(<StrategyBuilder />);
    await user.click(screen.getByRole("tab", { name: "JSON spec" }));
    await user.type(screen.getByLabelText("Strategy spec JSON"), "oops");
    await user.click(screen.getByRole("button", { name: "Use this" }));
    expect(screen.getByText(/Invalid JSON/)).toBeInTheDocument();
  });
});

describe("Go live", () => {
  it("needs the typed phrase and warns about short paper runs", async () => {
    const { user } = renderWithClient(<StrategiesView />);
    await user.click((await screen.findAllByRole("button", { name: "Go live" }))[0]);
    expect(screen.getByText(/Not recommended — run in paper ≥7 days first/)).toBeInTheDocument();
    const confirm = screen.getAllByRole("button", { name: "Go live" }).at(-1)!;
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText(/to confirm/), "GO LIVE");
    await user.click(confirm);
    await vi.waitFor(() => expect(db.mode.current).toBe("live"));
  });

  it("asks for the phrase again after the dialog is closed", async () => {
    const { user } = renderWithClient(<StrategiesView />);
    await user.click((await screen.findAllByRole("button", { name: "Go live" }))[0]);
    await user.type(screen.getByLabelText(/to confirm/), "GO LIVE");
    await user.click(screen.getByRole("button", { name: "Stay in paper" }));
    await user.click(screen.getAllByRole("button", { name: "Go live" })[0]);
    expect(screen.getByLabelText(/to confirm/)).toHaveValue("");
    expect(screen.getAllByRole("button", { name: "Go live" }).at(-1)).toBeDisabled();
  });
});
