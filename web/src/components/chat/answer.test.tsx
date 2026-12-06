import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderWithClient } from "@/test/render";
import { Answer } from "./answer";

const MARKDOWN = "**Current prices:**\n\n- NVDA looks stretched\n\n| Scenario | NVDA |\n|---|---|\n| Bull | 180 |";

describe("Answer", () => {
  it("renders markdown instead of raw asterisks and pipes", () => {
    renderWithClient(<Answer text={MARKDOWN} />);
    expect(screen.getByText("Current prices:").tagName).toBe("STRONG");
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(screen.queryByText(/\*\*/)).not.toBeInTheDocument();
  });

  it("turns token mentions into chips once prices load", async () => {
    renderWithClient(<Answer text="NVDA looks stretched" />);
    expect(await screen.findByText("NVDA", { selector: "span" })).toBeInTheDocument();
  });
});
