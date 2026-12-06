import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { AppShell } from "./app-shell";
import { WalletGate } from "./wallet-gate";

vi.mock("next/navigation", () => ({ usePathname: () => "/portfolio", useRouter: () => ({ replace: vi.fn(), push: vi.fn() }) }));

describe("AppShell", () => {
  it("shows only the unlock card while the wallet is locked", async () => {
    db.wallet.locked = true;
    renderWithClient(
      <WalletGate>
        <AppShell>
          <p>page</p>
        </AppShell>
      </WalletGate>,
    );
    expect(await screen.findByRole("heading", { name: /Herdr is locked/ })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Pause all" })).not.toBeInTheDocument();
    expect(screen.queryByText("page")).not.toBeInTheDocument();
  });
});
