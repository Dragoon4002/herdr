"use client";

import { AlertTriangle, Check, CircleSlash, Loader2, Wrench, X } from "lucide-react";
import { motion } from "motion/react";
import type { ChatTurn } from "@/hooks/use-chat";
import type { Forecast, ToolCall } from "@/lib/api/types";
import { cn } from "@/lib/utils";
import { ChatCommitteeProgress } from "@/components/committee/live-committee";
import { ExecuteDecision } from "@/components/trade/execute-decision";
import { DecisionForecast, ForecastChart } from "@/components/forecast/forecast-chart";
import { Answer } from "./answer";
import { ProposalCard } from "./proposal-card";
import { VerdictCard } from "./verdict-card";

const TOOL_ICON = { running: Loader2, done: Check, error: X, stopped: CircleSlash };
const COMMITTEE_TOOL = "committee_run";
const FORECAST_TOOL = "forecast_run";

function ToolChip({ tool }: { tool: ToolCall }) {
  const Icon = TOOL_ICON[tool.status] ?? Loader2;
  const arg = tool.args ? Object.values(tool.args)[0] : undefined;
  return (
    <motion.li
      layout
      initial={{ opacity: 0, scale: 0.9 }}
      animate={{ opacity: 1, scale: 1 }}
      className="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs text-muted-foreground"
    >
      <Wrench aria-hidden className="size-3 text-muted-foreground" />
      <span className="font-mono">{tool.name}</span>
      {arg !== undefined && <span className="text-muted-foreground">{String(arg)}</span>}
      <Icon aria-label={tool.status} className={cn("size-3", tool.status === "running" && "animate-spin", tool.status === "done" ? "text-bull" : tool.status === "error" && "text-bear")} />
    </motion.li>
  );
}

// One quiet line instead of a chip per call; the full list opens on demand.
function ToolSummary({ tools }: { tools: ToolCall[] }) {
  const running = tools.some((t) => t.status === "running");
  const failed = tools.filter((t) => t.status === "error").length;
  return (
    <details className="group text-sm text-muted-foreground">
      <summary className="inline-flex cursor-pointer list-none items-center gap-2 hover:text-foreground">
        {running ? <Loader2 aria-hidden className="size-3.5 animate-spin" /> : <Wrench aria-hidden className="size-3.5" />}
        Used {tools.length} tool{tools.length > 1 ? "s" : ""}
        {failed > 0 && <span className="text-bear">· {failed} failed</span>}
      </summary>
      <ul aria-label="Tools used" className="mt-3 flex flex-wrap gap-1.5">
        {tools.map((t) => (
          <ToolChip key={t.id} tool={t} />
        ))}
      </ul>
    </details>
  );
}

function Thinking() {
  return (
    <span role="status" className="inline-flex items-center gap-2 text-sm text-muted-foreground">
      <span aria-hidden className="flex gap-1">
        {[0, 1, 2].map((i) => (
          <motion.span
            key={i}
            className="size-1.5 rounded-full bg-brass"
            animate={{ y: [0, -4, 0] }}
            transition={{ duration: 0.8, repeat: Infinity, delay: i * 0.12 }}
          />
        ))}
      </span>
      The herd is working
    </span>
  );
}

export function ChatMessage({ turn, streaming }: { turn: ChatTurn; streaming: boolean }) {
  if (turn.role === "user") {
    return (
      <div className="flex justify-end">
        <p className="max-w-[80%] rounded-2xl bg-raised px-5 py-3 text-[1.05rem] break-words whitespace-pre-wrap">{turn.text}</p>
      </div>
    );
  }
  const empty = !turn.text && !turn.tools.length && !turn.error;
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{streaming ? "Working" : turn.error ? "Stopped" : "Finished"}</p>
      {turn.tools.length > 0 && <ToolSummary tools={turn.tools} />}
      {streaming && empty && <Thinking />}
      {turn.tools
        .filter((t) => t.name === COMMITTEE_TOOL && t.status === "running")
        .map((t) => (
          <ChatCommitteeProgress key={t.id} asset={String(t.args?.asset ?? "")} />
        ))}
      {turn.text && <Answer text={turn.text} />}
      {turn.tools
        .filter((t) => t.name === FORECAST_TOOL && t.result && t.args?.asset)
        .map((t) => (
          <ForecastChart key={t.id} asset={String(t.args!.asset)} forecast={t.result as unknown as Forecast} />
        ))}
      {turn.verdict && <VerdictCard verdict={turn.verdict} />}
      {turn.verdict && <DecisionForecast decisionId={turn.verdict.decision_id} />}
      {turn.verdict && !turn.proposal && !streaming && turn.verdict.verdict !== "Hold" && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl border border-dashed bg-card px-4 py-3">
          <p className="text-sm text-muted-foreground">
            {turn.verdict.manual ? "Place this order? No committee ran; the risk gate still checks it." : "Act on this verdict? The committee sized it; the risk gate still checks it."}
          </p>
          <ExecuteDecision decisionId={turn.verdict.decision_id} />
        </div>
      )}
      {turn.proposal && <ProposalCard proposal={turn.proposal} />}
      {turn.error && (
        <p role="alert" className="flex items-start gap-2 rounded-lg border border-bear/40 bg-bear/5 px-3 py-2 text-sm">
          <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-bear" />
          {turn.error}
        </p>
      )}
    </div>
  );
}
