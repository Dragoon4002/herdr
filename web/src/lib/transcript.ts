import type { Decision } from "./api/types";
import { stepLabel, type CommitteeRun } from "./committee";

export interface AgentMessage {
  key: string;
  agent: string;
  title: string;
  text: string;
  pending: boolean;
}

const SPEAKER_AGENT: Record<string, string> = { Bull: "bull", Bear: "bear", Trader: "trader", "Portfolio manager": "pm" };

const agentOf = (speaker: string) => SPEAKER_AGENT[speaker] ?? (speaker.endsWith(" risk") ? `risk_${speaker.slice(0, -5).toLowerCase()}` : speaker.toLowerCase());

const message = (key: string, agent: string, round: number, text: string): AgentMessage => ({ key, agent, title: stepLabel({ agent, round }), text, pending: false });

// Live steps carry the full text once the orchestrator sends it; older events only have the clipped summary.
export function messagesOf(run: CommitteeRun): AgentMessage[] {
  return run.steps.map((s) => ({ ...message(s.key, s.agent, s.round, s.text || s.summary), pending: s.status !== "done" }));
}

// The stored decision is the complete record, so finished runs read from it rather than the event tail.
export function transcriptOf(d: Decision): AgentMessage[] {
  const analysts = d.reports.map((r) => message(`a:${r.analyst}`, r.analyst.toLowerCase(), 0, r.summary));
  const legends = d.legends.map((l) => message(`l:${l.legend}`, `legend_${l.legend}`, 0, `**${l.signal}**, ${Math.round(l.confidence)}% confident\n\n${l.reasoning}`));
  const turns = d.debate.map((t, i) => {
    const agent = agentOf(t.speaker);
    const text = agent === "pm" ? `**${d.verdict.verdict}**, ${Math.round(d.verdict.confidence)}% confident\n\n${t.text}` : t.text;
    return message(`d:${i}`, agent, t.round, text);
  });
  return [...analysts, ...legends, ...turns];
}
