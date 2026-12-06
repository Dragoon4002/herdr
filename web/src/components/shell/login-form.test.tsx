import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MOCK_SESSION_KEY } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { LoginForm } from "./login-form";

const replace = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace, push: vi.fn() }) }));

describe("LoginForm", () => {
  it("rejects a wrong passphrase with a clear message", async () => {
    localStorage.setItem(MOCK_SESSION_KEY, "0");
    const { user } = renderWithClient(<LoginForm />);
    await user.type(screen.getByLabelText("Master passphrase"), "nope");
    await user.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/didn’t match/);
    expect(localStorage.getItem(MOCK_SESSION_KEY)).toBe("0");
  });

  it("signs in and returns to the page that asked for it", async () => {
    localStorage.setItem(MOCK_SESSION_KEY, "0");
    sessionStorage.setItem("herdr.return_to", "/approvals");
    const { user } = renderWithClient(<LoginForm />);
    await user.type(screen.getByLabelText("Master passphrase"), "correct horse battery");
    await user.click(screen.getByRole("button", { name: "Sign in" }));
    await vi.waitFor(() => expect(replace).toHaveBeenCalledWith("/approvals"));
    expect(localStorage.getItem(MOCK_SESSION_KEY)).toBe("1");
  });
});
