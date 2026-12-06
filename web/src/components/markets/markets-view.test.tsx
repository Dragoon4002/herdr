import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderWithClient } from "@/test/render";
import { MarketsView } from "./markets-view";

describe("MarketsView", () => {
  it("splits Hedera markets into crypto, stocks and stables", async () => {
    const { user } = renderWithClient(<MarketsView />);
    expect(await screen.findByRole("link", { name: /^HBAR\s*Hedera/ })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /NVDA/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Stocks" }));
    expect(await screen.findByRole("link", { name: /NVDA/ })).toHaveAttribute("href", "/markets/NVDA");
    expect(await screen.findByText(/US stock market closed — tokenized stocks trade Mon 02:00 – Sat 02:00 Berlin/)).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Stables" }));
    expect(await screen.findByRole("link", { name: /USDC/ })).toBeInTheDocument();
  });

  it("shows the stocks notice once, before the first stock joins the watchlist", async () => {
    const { user } = renderWithClient(<MarketsView />);
    await user.click(screen.getByRole("tab", { name: "Stocks" }));
    await user.click(await screen.findByRole("button", { name: "Add TSLA to watchlist" }));
    const dialog = screen.getByRole("alertdialog");
    expect(within(dialog).getByText(/restricts US persons/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: /i understand/i }));
    expect(screen.getByRole("button", { name: "Remove TSLA from watchlist" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Add AAPL to watchlist" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  });
});
