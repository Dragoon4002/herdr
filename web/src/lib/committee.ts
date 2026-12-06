import type { HerdrEvent } from "./api/types";

export const PROGRESS_EVENT = "committee.progress";
// Matches the orchestrator's TRIGGER_TIMEOUT: a run still "running" after this has died.
const RUN_TIMEOUT_MS = 10 * 60_000;

export interface CommitteeStep {
  key: string;
  stage: string;
  agent: string;
  round: number;
  status: "started" | "done";
  summary: string;
  text: string;
}

export interface CommitteeRun {
  decisionId: number;
  asset: string;
  startedAt: string;
  state: "running" | "done" | "failed";
  steps: CommitteeStep[];
  verdict?: string;
  error?: string;
}

interface Progress {
  decision_id: number;
  asset: string;
  stage: string;
  agent?: string;
  round?: number;
  status: "started" | "done";
  summary?: string;
  text?: string;
}

function apply(run: CommitteeRun, p: Progress) {
  if (p.stage === "verdict") Object.assign(run, { state: "done", verdict: p.summary });
  else if (p.stage === "failed") Object.assign(run, { state: "failed", error: p.summary });
  if (!p.agent) return;
  const key = `${p.agent}:${p.round ?? 0}`;
  const step = run.steps.find((s) => s.key === key);
  const next = { key, stage: p.stage, agent: p.agent, round: p.round ?? 0, status: p.status, summary: p.summary ?? "", text: p.text ?? "" };
  if (!step) run.steps.push(next);
  else if (next.status === "done") Object.assign(step, next);
}

// Events arrive newest first from the feed; runs are rebuilt oldest first so steps keep their order.
export function committeeRuns(events: HerdrEvent[]): CommitteeRun[] {
  const runs = new Map<number, CommitteeRun>();
  const progress = events.filter((e) => e.type === PROGRESS_EVENT).sort((a, b) => a.id - b.id);
  for (const e of progress) {
    const p = e.payload as unknown as Progress;
    if (!runs.has(p.decision_id)) runs.set(p.decision_id, { decisionId: p.decision_id, asset: p.asset, startedAt: e.ts, state: "running", steps: [] });
    apply(runs.get(p.decision_id)!, p);
  }
  return [...runs.values()].sort((a, b) => b.decisionId - a.decisionId);
}

export const latestRun = (events: HerdrEvent[], asset: string) => committeeRuns(events).find((r) => r.asset === asset);
export const runFor = (events: HerdrEvent[], decisionId: number) => committeeRuns(events).find((r) => r.decisionId === decisionId);
export const isActive = (run: CommitteeRun, now: number) => run.state === "running" && now - Date.parse(run.startedAt) < RUN_TIMEOUT_MS;

interface StoredDecision {
  state: "running" | "failed" | "done";
  verdict: { verdict: string; confidence: number };
}

// The stream can miss a run's last event (reconnects, the event tail); the stored decision is the truth.
export function settle(run: CommitteeRun, decision?: StoredDecision): CommitteeRun {
  if (run.state !== "running" || !decision || decision.state === "running") return run;
  if (decision.state === "failed") return { ...run, state: "failed", error: "the run stopped; open the decision for details" };
  return { ...run, state: "done", verdict: `${decision.verdict.verdict}, ${Math.round(decision.verdict.confidence)}% confident` };
}

const titled = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const NAMES: Record<string, string> = { onchain: "On-chain analyst", trader: "Trader", pm: "Portfolio manager", manager: "Manager order" };

export function stepLabel({ agent, round }: { agent: string; round: number }): string {
  if (NAMES[agent]) return NAMES[agent];
  if (agent === "bull" || agent === "bear") return `${titled(agent)}, round ${round}`;
  if (agent.startsWith("legend_")) return `${titled(agent.slice(7))} lens`;
  if (agent.startsWith("risk_")) return `${titled(agent.slice(5))} risk`;
  return `${titled(agent)} analyst`;
}
