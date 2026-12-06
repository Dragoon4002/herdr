import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { server } from "@/mocks/server";
import { renderWithClient } from "@/test/render";
import { MarketsView } from "./markets-view";

describe("MarketsView", () => {
  it("splits h-tokens into crypto, stocks and index with their price source", async () => {
    const { user } = renderWithClient(<MarketsView />);
    expect(screen.getByRole("status", { name: "Loading markets" })).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /hBTC/ })).toHaveAttribute("href", "/markets/BTC");
    expect(screen.queryByRole("link", { name: /hNVDA/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Stocks" }));
    expect(await screen.findByRole("link", { name: /hNVDA/ })).toHaveAttribute("href", "/markets/NVDA");
    expect(screen.getByRole("cell", { name: "Hyperliquid xyz:NVDA" })).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Index" }));
    expect(await screen.findByRole("link", { name: /hNDX/ })).toBeInTheDocument();
  });

  it("shows an empty group and a load error", async () => {
    server.use(http.get("*/api/marketdata/htokens", () => HttpResponse.json([])));
    renderWithClient(<MarketsView />);
    expect(await screen.findByText("No crypto tokens yet")).toBeInTheDocument();
  });

  it("explains a failed load", async () => {
    server.use(http.get("*/api/marketdata/htokens", () => HttpResponse.json({ error: { code: "down", message: "marketdata is down" } }, { status: 503 })));
    renderWithClient(<MarketsView />);
    expect(await screen.findByRole("alert")).toHaveTextContent("marketdata is down");
  });
});
