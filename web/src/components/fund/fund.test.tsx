import { screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { fundEvents, makeFund } from "@/mocks/fixtures";
import { db } from "@/mocks/handlers";
import { server } from "@/mocks/server";
import { renderWithClient } from "@/test/render";
import { sharePriceSeries } from "./fund-panels";
import { FundView } from "./fund-view";

function seedFund(overrides: Partial<ReturnType<typeof makeFund>> = {}) {
  db.fund = { ...makeFund("Herdr Alpha", "HALPHA"), ...overrides };
  fundEvents(db.fund).forEach((e, i) => db.events.unshift({ ...e, id: 5000 - i }));
}

describe("sharePriceSeries", () => {
  it("starts at $1 on creation, adds settlements and ends at the live price", () => {
    const fund = { ...makeFund("Herdr Alpha", "HALPHA"), sharePriceUsd: "1.05" };
    const events = fundEvents(fund).map((e, i) => ({ ...e, id: i }));
    const prices = sharePriceSeries(events, fund, Date.now()).map((p) => p.price);
    expect(prices).toEqual([1, 1.0412, 1.05]);
  });
});

describe("FundView", () => {
  it("shows a loading state first", () => {
    renderWithClient(<FundView />);
    expect(screen.getByRole("status", { name: "Loading your fund" })).toBeInTheDocument();
  });

  it("says what failed when the fund can't load", async () => {
    server.use(http.get("*/api/executor/fund", () => HttpResponse.json({ error: { code: "rpc_down", message: "Hedera RPC timed out" } }, { status: 502 })));
    renderWithClient(<FundView />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Hedera RPC timed out");
    expect(screen.getByRole("button", { name: /Retry/ })).toBeInTheDocument();
  });

  it("offers the create wizard when there is no fund and deploys one", async () => {
    const { user } = renderWithClient(<FundView />);
    expect(await screen.findByRole("heading", { name: "Create your fund" })).toBeInTheDocument();
    const stocks = await screen.findByRole("group", { name: "Stocks" });
    expect(within(stocks).getByRole("button", { name: "hNVDA" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.queryByRole("button", { name: "hUSDC" })).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("Fund name"), "Herdr Alpha");
    await user.type(screen.getByLabelText("Share symbol"), "HALPHA");
    await user.click(within(stocks).getByRole("button", { name: "hTSLA" }));
    await user.click(screen.getByRole("button", { name: "Deploy fund" }));

    expect(screen.getByText("Registering AI identity on Hedera (HCS-14)")).toBeInTheDocument();
    await user.click(await screen.findByRole("button", { name: "Open fund dashboard" }));
    expect(await screen.findByRole("heading", { name: "Herdr Alpha" })).toBeInTheDocument();
  });

  it("renders the dashboard with HashScan testnet links and settles", async () => {
    seedFund();
    const { user } = renderWithClient(<FundView />);
    expect(await screen.findByText("Net asset value")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Vault on HashScan/ })).toHaveAttribute("href", expect.stringMatching(/^https:\/\/hashscan\.io\/testnet\/contract\//));
    expect(screen.getByRole("link", { name: /Topic 0\.0\.5148901/ })).toHaveAttribute("href", "https://hashscan.io/testnet/topic/0.0.5148901");
    expect(screen.getByRole("cell", { name: /hNVDA/ })).toBeInTheDocument();
    expect(await screen.findByText(/Fund swapped 1000 hUSDC for 5.41 hNVDA/)).toBeInTheDocument();
    expect(screen.queryByText("Paused")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Settle now" }));
    expect(await screen.findByRole("link", { name: /View transaction/ })).toHaveAttribute("href", expect.stringMatching(/hashscan\.io\/testnet\/transaction\/0x/));
  });

  it("flags a paused fund and an empty vault", async () => {
    seedFund({ paused: true, holdings: [], pending: { depositUsdc: "0", redeemShares: "0", investors: 0 } });
    renderWithClient(<FundView />);
    expect(await screen.findByText("Paused")).toBeInTheDocument();
    expect(screen.getByText("The vault is empty")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Settle now" })).toBeDisabled();
  });

  it("adds and removes allowlisted investors with HashScan receipts", async () => {
    seedFund();
    const { user } = renderWithClient(<FundView />);
    const list = await screen.findByRole("list", { name: "Allowlisted wallets" });
    expect(within(list).getByText("manager")).toBeInTheDocument();
    expect(within(list).queryByRole("button", { name: /Remove/ })).not.toBeInTheDocument();

    const input = screen.getByLabelText("Investor wallet address");
    await user.type(input, "0x419e");
    expect(screen.getByText(/40 hex characters/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add" })).toBeDisabled();

    const investor = "0x419e5ad68d2ff4d1786fe4bb7ebe7b3563a5a6d7";
    await user.clear(input);
    await user.type(input, investor);
    await user.click(screen.getByRole("button", { name: "Add" }));
    expect(await screen.findByRole("link", { name: /View transaction/ })).toHaveAttribute("href", expect.stringMatching(/hashscan\.io\/testnet\/transaction\/0x/));
    expect(input).toHaveValue("");
    await user.click(await within(list).findByRole("button", { name: `Remove ${investor}` }));
    expect(await screen.findByText(/removed\./)).toBeInTheDocument();
    expect(within(list).queryByRole("button", { name: /Remove/ })).not.toBeInTheDocument();
  });
});
