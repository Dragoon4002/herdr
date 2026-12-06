import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Delta, ModeBadge, VerdictPill } from "./signals";

describe("ModeBadge", () => {
  it("names the mode for screen readers and styles live distinctly", () => {
    const { rerender } = render(<ModeBadge mode="paper" />);
    expect(screen.getByTestId("mode-badge")).toHaveTextContent("Paper trading mode");
    rerender(<ModeBadge mode="live" />);
    expect(screen.getByTestId("mode-badge")).toHaveTextContent("Live trading mode");
    expect(screen.getByTestId("mode-badge").className).toMatch(/bg-bear/);
  });
});

describe("tone helpers", () => {
  it("does not rely on color alone for direction", () => {
    const { container } = render(<Delta value={-2}>-2%</Delta>);
    expect(container.querySelector("svg")).toBeInTheDocument();
    expect(container.firstChild).toHaveClass("text-bear");
  });

  it("maps verdicts to tone", () => {
    render(<VerdictPill verdict="Overweight" />);
    expect(screen.getByText("Overweight")).toHaveClass("text-bull");
  });
});
