import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { KillSwitch } from "./kill-switch";

describe("KillSwitch", () => {
  it("asks for confirmation, then pauses and offers resume", async () => {
    const { user } = renderWithClient(<KillSwitch />);
    await user.click(await screen.findByRole("button", { name: /pause all/i }));
    expect(screen.getByRole("alertdialog", { name: /pause all trading/i })).toBeInTheDocument();
    expect(db.mode.paused).toBe(false);

    await user.click(screen.getByRole("button", { name: /pause and cancel orders/i }));
    expect(await screen.findByRole("button", { name: /resume trading/i })).toBeInTheDocument();
    expect(db.mode.paused).toBe(true);
    expect(db.orders.filter((o) => o.status === "open" || o.status === "submitted")).toHaveLength(0);
  });

  it("can be dismissed without pausing", async () => {
    const { user } = renderWithClient(<KillSwitch />);
    await user.click(await screen.findByRole("button", { name: /pause all/i }));
    await user.click(screen.getByRole("button", { name: /keep trading/i }));
    expect(db.mode.paused).toBe(false);
  });
});
