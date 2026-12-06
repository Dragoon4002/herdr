import { screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LimitsView } from "@/components/limits/limits-view";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { AgentsSection } from "./agents-section";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));

describe("LimitsView", () => {
  it("applies a tightened limit at once", async () => {
    const { user } = renderWithClient(<LimitsView />);
    const input = await screen.findByLabelText("Per-trade cap");
    await user.clear(input);
    await user.type(input, "15");
    await user.click(screen.getByRole("button", { name: "Tighten" }));
    await vi.waitFor(() => expect(db.limits.limits.per_trade_usd).toBe("15"));
    expect(db.limits.pending).toHaveLength(0);
  });

  it("holds a loosened limit until confirmed", async () => {
    const { user } = renderWithClient(<LimitsView />);
    const input = await screen.findByLabelText("Per-trade cap");
    await user.clear(input);
    await user.type(input, "80");
    await user.click(screen.getByRole("button", { name: "Request" }));
    const confirm = await screen.findByRole("button", { name: "Confirm Per-trade cap $80" });
    expect(db.limits.limits.per_trade_usd).not.toBe("80");
    await user.click(confirm);
    await vi.waitFor(() => expect(db.limits.limits.per_trade_usd).toBe("80"));
  });
});

describe("AgentsSection", () => {
  it("shows a new token once with an install snippet, and revokes", async () => {
    const { user } = renderWithClient(<AgentsSection />);
    await user.click(await screen.findByRole("button", { name: /Create token/ }));
    const status = await screen.findByRole("status");
    expect(within(status).getByText(/claude mcp add --transport http herdr/)).toBeInTheDocument();
    expect(within(status).getByText(/^hdr_/)).toBeInTheDocument();

    const list = await screen.findByRole("list", { name: "Connected agents" });
    const before = within(list).getAllByRole("listitem").length;
    await user.click(within(list).getAllByRole("button", { name: /Revoke/ })[0]);
    await vi.waitFor(() => expect(within(list).getAllByRole("listitem").length).toBe(before - 1));
  });
});
