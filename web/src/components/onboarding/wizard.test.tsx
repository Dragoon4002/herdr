import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { precisionScore } from "@/components/forecast/forecast-form";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { passphraseProblem } from "./passphrase-step";
import { WalletStep } from "./wallet-step";
import { SetupWizard } from "./wizard";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));

const KEY = `0x${"ab".repeat(32)}`;

describe("passphraseProblem", () => {
  it("requires length and a match", () => {
    expect(passphraseProblem("short", "short")).toMatch(/at least 12/);
    expect(passphraseProblem("correct horse battery", "correct horse batter")).toMatch(/don’t match/);
    expect(passphraseProblem("correct horse battery", "correct horse battery")).toBeNull();
  });
});

describe("precisionScore", () => {
  it("orders presets from fast to precise", () => {
    expect(precisionScore(20, 128)).toBeLessThan(precisionScore(30, 256));
    expect(precisionScore(30, 256)).toBeLessThan(precisionScore(100, 512));
  });
});

describe("SetupWizard", () => {
  it("walks from passphrase to a paper-mode finish", async () => {
    const { user } = renderWithClient(<SetupWizard />);

    await user.type(screen.getByLabelText("Setup code"), "7Q4K-29XD");
    await user.type(screen.getByLabelText("Master passphrase"), "correct horse battery");
    await user.type(screen.getByLabelText("Type it again"), "correct horse battery");
    await user.click(screen.getByRole("button", { name: "Continue" }));

    await user.click(await screen.findByRole("radio", { name: /use my own agent/i }));
    await user.click(screen.getByRole("button", { name: /continue without a model/i }));

    await user.click(await screen.findByRole("radio", { name: /on this machine/i }));
    expect(screen.getByText("make forecast-native")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /save and continue/i }));
    expect(db.forecast.backend).toBe("native");

    await user.click(await screen.findByRole("tab", { name: /import key/i }));
    await user.type(screen.getByLabelText("ECDSA private key"), KEY);
    await user.click(screen.getByRole("button", { name: "Import key" }));
    expect(await screen.findByText(/Account 0.0.4821337 is ready/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Continue" }));

    expect(await screen.findByLabelText("Hedera RPC URL")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Continue" }));

    expect(screen.queryByText(/Token access/)).not.toBeInTheDocument();
    await user.click(await screen.findByRole("radio", { name: /conservative/i }));
    await user.click(screen.getByRole("button", { name: /use conservative/i }));
    expect(await screen.findByRole("heading", { name: /what should herdr watch/i })).toBeInTheDocument();
    expect(db.limits.limits.per_trade_usd).toBe("10");

    await user.click(screen.getByRole("button", { name: /TSLA/ }));
    expect(screen.getByRole("alertdialog", { name: /before you add stocks/i })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /i understand/i }));
    expect(screen.getByRole("button", { name: /TSLA/ })).toHaveAttribute("aria-pressed", "true");

    await user.click(screen.getByRole("button", { name: /save watchlist/i }));
    await user.type(await screen.findByLabelText("Fund name"), "Herdr Alpha");
    await user.type(screen.getByLabelText("Share symbol"), "HALPHA");
    await user.click(await screen.findByRole("button", { name: /deploy fund/i }));
    expect(await screen.findByRole("heading", { name: "Herdr Alpha is registered" }, { timeout: 6000 })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByRole("heading", { name: "Herdr is ready" })).toBeInTheDocument();
    expect(screen.getByTestId("mode-badge")).toHaveTextContent("Paper");
  });

  it("generates an unfunded wallet and continues in paper mode", async () => {
    Object.assign(db.wallet, { account_id: "", balances: null });
    const { user } = renderWithClient(<WalletStep passphrase="correct horse battery" onDone={() => {}} />);
    await user.click(screen.getByRole("button", { name: /generate a wallet/i }));
    await user.click(await screen.findByLabelText(/saved the backup/i));
    await user.click(screen.getByRole("button", { name: /continue to funding/i }));
    await user.click(await screen.findByRole("button", { name: /paper trade without funding/i }));
    expect(await screen.findByText(/not activated yet/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Continue" })).toBeEnabled();
  });

  it("restarts at the passphrase after a reload and flags a mismatch", async () => {
    localStorage.setItem("herdr.setup.step", "3");
    const { user } = renderWithClient(<SetupWizard />);
    expect(screen.getByRole("heading", { name: "Secure this instance" })).toBeInTheDocument();
    await user.type(screen.getByLabelText("Setup code"), "7Q4K-29XD");
    await user.type(screen.getByLabelText("Master passphrase"), "correct horse battery");
    await user.type(screen.getByLabelText("Type it again"), "nope");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByRole("alert")).toHaveTextContent(/don’t match/);
  });

  it("rejects a wrong setup code", async () => {
    const { user } = renderWithClient(<SetupWizard />);
    await user.type(screen.getByLabelText("Setup code"), "abc");
    await user.type(screen.getByLabelText("Master passphrase"), "correct horse battery");
    await user.type(screen.getByLabelText("Type it again"), "correct horse battery");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByText(/didn’t match the one in the orchestrator logs/)).toBeInTheDocument();
  });
});
