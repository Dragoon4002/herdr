import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { OrdersView } from "@/components/orders/orders-view";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { ApprovalsView } from "./approvals-view";

describe("ApprovalsView", () => {
  it("shows the held trade with countdown and risk checks, and approving executes it", async () => {
    const { user } = renderWithClient(<ApprovalsView />);
    const card = await screen.findByRole("article", { name: "Buy NVDA with $250" });
    expect(card).toHaveTextContent(/above your \$20 approval threshold/);
    expect(screen.getByLabelText(/Expires in 1[34]:/)).toBeInTheDocument();
    const ordersBefore = db.orders.length;

    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText("Nothing waiting for you")).toBeInTheDocument();
    expect(db.orders.length).toBe(ordersBefore + 1);
    expect(db.orders[0].action.asset_out).toBe("NVDA");
  });

  it("rejecting removes it without an order", async () => {
    const { user } = renderWithClient(<ApprovalsView />);
    await user.click(await screen.findByRole("button", { name: "Reject" }));
    await waitFor(() => expect(db.approvals).toHaveLength(0));
    expect(db.orders.every((o) => o.action.amount !== "250000000")).toBe(true);
  });
});

describe("OrdersView", () => {
  it("separates open orders from history and tracks SODAX intents", async () => {
    const { user } = renderWithClient(<OrdersView />);
    expect(await screen.findByRole("tab", { name: "Open (2)" })).toBeInTheDocument();
    expect(screen.getByLabelText("SODAX intent: pending")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Cancel Limit buy HBAR/ }));
    await waitFor(() => expect(db.orders.find((o) => o.id === "ord_7f3a")?.status).toBe("cancelled"));
    await user.click(screen.getByRole("tab", { name: /History/ }));
    expect(await screen.findByLabelText("SODAX intent: solved")).toBeInTheDocument();
  });
});
