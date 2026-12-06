"use client";

import { ArrowLeft, ShieldCheck, ShieldX } from "lucide-react";
import Link from "next/link";
import { VerdictCard } from "@/components/chat/verdict-card";
import { AgentChat } from "@/components/committee/agent-chat";
import { ForecastChart } from "@/components/forecast/forecast-chart";
import { DecisionOutcome } from "@/components/committee/live-committee";
import { Panel } from "@/components/herd/panel";
import { QueryState } from "@/components/herd/query-state";
import { HashScanLink, VerdictPill } from "@/components/herd/signals";
import { ActionFacts } from "@/components/trade/action-summary";
import { RiskChecks } from "@/components/trade/risk-checks";
import { useDecision, useDecisionMessage, useEventLog, useHcsRecords } from "@/lib/api/queries";
import { runFor } from "@/lib/committee";
import type { Decision } from "@/lib/api/types";
import { messagesOf, transcriptOf } from "@/lib/transcript";
import { cn } from "@/lib/utils";

const TRIGGER_TEXT: Record<string, string> = {
  chat: "a question in chat",
  manual_order: "a manager order in chat",
  "monitor.fired": "a monitor firing",
  "strategy.signal": "a strategy signal",
  "schedule.tick": "the schedule",
  "risk.breach": "a risk breach",
  "approval.timeout": "an expired approval",
};

function Transcript({ decision }: { decision: Decision }) {
  return (
    <Panel title={decision.verdict.manual ? "Manager order" : "How the committee got there"}>
      <AgentChat messages={transcriptOf(decision)} />
    </Panel>
  );
}

function LiveRun({ decision }: { decision: Decision }) {
  const events = useEventLog();
  const run = runFor(events.data ?? [], decision.id);
  return (
    <Panel title="The committee is deliberating">
      {run?.steps.length ? <AgentChat messages={messagesOf(run)} live /> : <p className="text-sm text-muted-foreground">Waiting for the first analyst to report…</p>}
    </Panel>
  );
}

function Outcome({ decision }: { decision: Decision }) {
  const risk = decision.risk_result;
  return (
    <Panel title="Risk gate">
      {!decision.action || !risk ? (
        <p className="text-sm text-muted-foreground">No trade proposed, so nothing went to the risk gate.</p>
      ) : (
        <div className="space-y-4">
          <p className={cn("flex items-center gap-2", risk.passed ? "text-bull" : "text-bear")}>
            {risk.passed ? <ShieldCheck aria-hidden className="size-5" /> : <ShieldX aria-hidden className="size-5" />}
            {risk.passed ? "Passed every check" : "Denied"}
          </p>
          <ActionFacts action={decision.action} />
          <RiskChecks risk={risk} />
        </div>
      )}
    </Panel>
  );
}

// The verdict itself sits on the fund's decisions topic; any order receipts come from the executor.
function Proof({ decision }: { decision: Decision }) {
  const fetched = useHcsRecords(decision.id);
  const verdict = useDecisionMessage(decision.id).data;
  const records = [...(verdict ? [verdict] : []), ...(decision.hcs.length ? decision.hcs : (fetched.data ?? []))];
  return (
    <Panel title="On-chain record">
      {records.length ? (
        <ul className="space-y-3">
          {records.map((r) => (
            <li key={`${r.topic_id}-${r.seq}`} className="space-y-1 text-sm">
              <p className="flex items-center gap-2">
                <ShieldCheck aria-hidden className="size-4 text-bull" /> Logged to topic <span className="font-mono">{r.topic_id}</span>, message {r.seq}
              </p>
              <HashScanLink href={r.hashscan_url} label="Verify on HashScan" />
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">No HCS record for this decision yet. Live decisions are logged once consensus is reached, usually within seconds.</p>
      )}
    </Panel>
  );
}

export function DecisionDetail({ id }: { id: string }) {
  const decision = useDecision(id);
  return (
    <div className="space-y-6">
      <Link href="/decisions" className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft aria-hidden className="size-4" /> Decisions
      </Link>
      <QueryState query={decision} label={`decision #${id}`}>
        {(d) => (
          <>
            <header className="flex flex-wrap items-center gap-3">
              <h1 className="text-3xl font-normal">
                Decision #{d.id}: {d.verdict.asset}
              </h1>
              <VerdictPill verdict={d.state === "running" ? "Running" : d.verdict.verdict} />
              <p className="w-full text-muted-foreground">
                Started by {TRIGGER_TEXT[d.trigger.type] ?? d.trigger.type}
                {d.trigger.detail && <>: “{d.trigger.detail}”</>}
              </p>
            </header>
            {d.state === "running" ? (
              <LiveRun decision={d} />
            ) : (
              <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_400px]">
                <div className="min-w-0 space-y-6">
                  {d.forecast && <ForecastChart asset={d.verdict.asset} forecast={d.forecast} />}
                  <Transcript decision={d} />
                </div>
                <div className="space-y-6">
                  {d.action && !d.risk_result ? <DecisionOutcome decisionId={d.id} debateLink={false} /> : <VerdictCard verdict={d.verdict} debateLink={false} />}
                  <Outcome decision={d} />
                  <Proof decision={d} />
                </div>
              </div>
            )}
          </>
        )}
      </QueryState>
    </div>
  );
}
