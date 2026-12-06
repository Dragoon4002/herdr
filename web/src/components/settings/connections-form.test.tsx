import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { ConnectionsForm } from "./connections-form";

describe("ConnectionsForm", () => {
  it("shows the current RPC source and rejects a non-mainnet RPC", async () => {
    const { user } = renderWithClient(<ConnectionsForm />);
    expect(await screen.findByText(/public Hashio default/)).toBeInTheDocument();
    await user.type(screen.getByLabelText("Hedera RPC URL"), "https://testnet.hashio.io/api");
    await user.click(screen.getByRole("button", { name: "Test and save" }));
    expect(await screen.findByText(/not Hedera mainnet/)).toBeInTheDocument();
    expect(db.network.hedera_rpc.source).toBe("default");
  });

  it("saves a mainnet RPC masked, and a SODAX key without echoing it", async () => {
    const { user } = renderWithClient(<ConnectionsForm />);
    await user.type(await screen.findByLabelText("Hedera RPC URL"), "https://mainnet.hedera.validationcloud.io/v1/abcdef1234567890");
    await user.click(screen.getByRole("button", { name: "Test and save" }));
    expect(await screen.findByText(/set by you/)).toBeInTheDocument();
    expect(screen.queryByText(/abcdef1234567890/)).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("SODAX API key"), "short");
    await user.click(screen.getByRole("button", { name: "Check and save" }));
    expect(await screen.findByText(/SODAX rejected that key/)).toBeInTheDocument();

    await user.clear(screen.getByLabelText("SODAX API key"));
    await user.type(screen.getByLabelText("SODAX API key"), "sdx_live_0123456789abcdef");
    await user.click(screen.getByRole("button", { name: "Check and save" }));
    await vi.waitFor(() => expect(db.network.sodax_key_set).toBe(true));
    expect(await screen.findByText(/A key is saved/)).toBeInTheDocument();
  });

  it("masks the RPC URL until revealed", async () => {
    const { user } = renderWithClient(<ConnectionsForm />);
    const input = await screen.findByLabelText("Hedera RPC URL");
    expect(input).toHaveAttribute("type", "password");
    await user.click(screen.getByRole("button", { name: "Show RPC URL" }));
    expect(input).toHaveAttribute("type", "text");
    await user.click(screen.getByRole("button", { name: "Hide RPC URL" }));
    expect(input).toHaveAttribute("type", "password");
  });
});
