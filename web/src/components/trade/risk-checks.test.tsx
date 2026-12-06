import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { RiskChecks } from "./risk-checks";

describe("RiskChecks", () => {
  it("explains the minimum practical stock trade when slippage fails", () => {
    render(<RiskChecks risk={{ passed: false, failed_check: "slippage", reason: "quote is 5.55% worse than market (max 1.00%)", checks: [] }} />);
    expect(screen.getByText(/fixed fee of about \$0\.50/)).toHaveTextContent(/\$10 or more/);
  });

  it("stays quiet for other denials", () => {
    render(<RiskChecks risk={{ passed: false, failed_check: "daily_cap", reason: "over", checks: [] }} />);
    expect(screen.queryByText(/fixed fee/)).not.toBeInTheDocument();
  });
});
