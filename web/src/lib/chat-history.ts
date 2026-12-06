import type { ChatProposal, ToolCall, Verdict } from "./api/types";

const FORECAST_TOOL = "forecast_run";

export interface HistoryTurn {
  id: string;
  role: "user" | "assistant";
  text: string;
  tools: ToolCall[];
  verdict?: Verdict;
  proposal?: ChatProposal;
}

interface Part {
  text?: string;
  functionCall?: { id?: string; name: string; args?: Record<string, unknown> };
  functionResponse?: { id?: string; name: string; response?: Record<string, unknown> };
}

export interface StoredMessage {
  id: number;
  content: { Content?: { role?: string; parts?: Part[] } };
}

function applyPart(turn: HistoryTurn, p: Part) {
  if (p.text) turn.text += p.text;
  if (p.functionCall) turn.tools.push({ id: p.functionCall.id || p.functionCall.name, name: p.functionCall.name, args: p.functionCall.args, status: "done" });
  const res = p.functionResponse;
  if (!res) return;
  const tool = turn.tools.find((t) => t.id === (res.id || res.name));
  if (tool && res.response?.error) tool.status = "error";
  else if (tool && res.name === FORECAST_TOOL) tool.result = res.response;
  if (res.response?.card) turn.verdict = res.response.card as Verdict;
  if (res.response?.proposal) turn.proposal = res.response.proposal as ChatProposal;
}

// The orchestrator stores raw ADK events; a user text part opens a new exchange, everything after it is the reply.
export function turnsFromHistory(messages: StoredMessage[]): HistoryTurn[] {
  const turns: HistoryTurn[] = [];
  for (const m of messages) {
    const content = m.content.Content;
    for (const p of content?.parts ?? []) {
      if (content?.role === "user" && p.text) {
        turns.push({ id: `u${m.id}`, role: "user", text: p.text, tools: [] }, { id: `a${m.id}`, role: "assistant", text: "", tools: [] });
        continue;
      }
      const reply = turns.at(-1);
      if (reply) applyPart(reply, p);
    }
  }
  return turns;
}
