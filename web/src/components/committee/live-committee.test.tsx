import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import type { HerdrEvent } from "@/lib/api/types";
import { server } from "@/mocks/server";
import { renderWithClient } from "@/test/render";
import { DecisionOutcome, LiveCommittee } from "./live-committee";

const step = (id: number, payload: Record<string, unknown>): HerdrEvent => ({
  id,
  ts: new Date().toISOString(),
  source: "orchestrator",
  type: "committee.progress",
  severity: "info",
  payload: { asset: "HBAR", decision_id: 77, round: 0, summary: "", ...payload },
  cause_id: null,
  depth: 1,
});

const serveEvents = (events: HerdrEvent[]) => server.use(http.get("*/api/strategy/events", () => HttpResponse.json({ events })));

describe("LiveCommittee", () => {
  it("shows each step as it lands and blocks a second run", async () => {
    serveEvents([
      step(3, { stage: "analysts", agent: "technical", status: "done", summary: "RSI 28, oversold" }),
      step(2, { stage: "analysts", agent: "news", status: "started" }),
      step(1, { stage: "start", status: "started" }),
    ]);
    renderWithClient(<LiveCommittee asset="HBAR" kind="crypto" />);
    expect(await screen.findByText("RSI 28, oversold")).toBeInTheDocument();
    expect(screen.getByText("News analyst")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent(/Deliberating, 1 of 2 steps/);
    expect(screen.getByRole("button", { name: /committee running/i })).toBeDisabled();
  });

  it("asks for a human, filter-skipping, non-acting run", async () => {
    serveEvents([]);
    let body: unknown;
    server.use(
      http.post("*/api/orchestrator/trigger", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ accepted: true, asset: "NVDA" }, { status: 202 });
      }),
    );
    const { user } = renderWithClient(<LiveCommittee asset="NVDA" kind="stock" />);
    await user.click(await screen.findByRole("button", { name: "Run committee now" }));
    expect(body).toEqual({ asset: "NVDA", kind: "stock", skip_filter: true, act: false });
    expect(await screen.findByText(/Gathering the market snapshot/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /committee running/i })).toBeDisabled();
  });

  it("settles from the stored decision when the stream missed the verdict", async () => {
    serveEvents([step(2, { stage: "analysts", agent: "technical", status: "started", decision_id: 42 }), step(1, { stage: "start", status: "started", decision_id: 42 })]);
    renderWithClient(<LiveCommittee asset="HBAR" kind="crypto" />);
    expect(await screen.findByText(/Committee verdict on/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run committee now" })).toBeEnabled();
  });

  it("treats a 409 as a run already in progress", async () => {
    serveEvents([]);
    server.use(
      http.post("*/api/orchestrator/trigger", () =>
        HttpResponse.json({ error: { code: "asset_running", message: "busy" } }, { status: 409 }),
      ),
    );
    const { user } = renderWithClient(<LiveCommittee asset="HBAR" kind="crypto" />);
    await user.click(await screen.findByRole("button", { name: "Run committee now" }));
    expect(await screen.findByRole("button", { name: /committee running/i })).toBeDisabled();
  });
});

describe("DecisionOutcome", () => {
  it("shows the gate's answer once the decision was executed", async () => {
    renderWithClient(<DecisionOutcome decisionId={37} />);
    expect(await screen.findByText(/Not executed:/)).toBeInTheDocument();
  });
});
