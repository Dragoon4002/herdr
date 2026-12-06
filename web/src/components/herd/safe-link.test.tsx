import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HashScanLink, SafeLink } from "./signals";

describe("SafeLink", () => {
  it("links http(s) URLs in a new tab", () => {
    render(<SafeLink href="https://news.example/a">Headline</SafeLink>);
    expect(screen.getByRole("link", { name: /Headline/ })).toHaveAttribute("href", "https://news.example/a");
  });

  it("renders plain text for unsafe URLs", () => {
    render(<SafeLink href="javascript:alert(1)">Headline</SafeLink>);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.getByText("Headline")).toBeInTheDocument();
  });

  it("guards HashScan links built from data", () => {
    render(<HashScanLink href="javascript:alert(1)" label="Verify on HashScan" />);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});
