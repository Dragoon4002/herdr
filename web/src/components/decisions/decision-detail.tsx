"use client";

import { ArrowLeft, ShieldCheck, ShieldX } from "lucide-react";
import Link from "next/link";
import { VerdictCard } from "@/components/chat/verdict-card";
import { CommitteeTimeline } from "@/components/committee/committee-timeline";
import { DecisionOutcome } from "@/components/committee/live-committee";
import { Panel } from "@/components/herd/panel";
import { QueryState } from "@/components/herd/query-state";
import { HashScanLink, VerdictPill } from "@/components/herd/signals";
import { ActionFacts } from "@/components/trade/action-summary";
import { RiskChecks } from "@/components/trade/risk-checks";
import { useDecision, useEventLog, useHcsRecords } from "@/lib/api/queries";
import { runFor } from "@/lib/committee";
import type { Decision, DebateTurn } from "@/lib/api/types";
import { cn } from "@/lib/utils";

const SPEAKER_STYLE: Record<string, string> = {
  Bull: "border-bull/50 text-bull",
  Bear: "border-bear/50 text-bear",
  Trader: "border-sky/50 text-sky",
  "Portfolio manager": "border-brass text-brass",
};

const TRIGGER_TEXT: Record<string, string> = {
  chat: "a question in chat",
  "monitor.fired": "a monitor firing",
  "strategy.signal": "a strategy signal",
  "schedule.tick": "the schedule",
  "risk.breach": "a risk breach",
  "approval.timeout": "an expired approval",
};

const STAGES: { title: string; match: (t: DebateTurn) => boolean }[] = [
  { title: "Bull and bear debate", match: (t) => t.speaker === "Bull" || t.speaker === "Bear" },
  { title: "Trader proposal", match: (t) => t.speaker === "Trader" },
  { title: "Risk team", match: (t) => t.speaker.endsWith("risk") },
  { title: "Portfolio manager", match: (t) => t.speaker === "Portfolio manager" },
];

function Turn({ turn }: { turn: DebateTurn }) {
  const style = SPEAKER_STYLE[turn.speaker] ?? "border-border text-muted-foreground";
  const right = turn.speaker === "Bear";
  return (
    <li className={cn("flex", right && "justify-end")}>
      <div className={cn("max-w-[92%] rounded-xl border-l-2 bg-raised/60 px-4 py-3 sm:max-w-[80%]", style.split(" ")[0], right && "border-r-2 border-l-0")}>
        <p className={cn("text-xs font-semibold", style.split(" ")[1])}>
          {turn.speaker}
          {turn.speaker === "Bull" || turn.speaker === "Bear" ? `, round ${turn.round}` : ""}
        </p>
        <p className="mt-1 text-sm text-foreground">{turn.text}</p>
      </div>
    </li>
  );
}

function Transcript({ decision }: { decision: Decision }) {
  return (
    <Panel title="How the committee got there">
      <ol className="space-y-8">
        <li>
          <h3 className="mb-3 text-sm font-semibold text-muted-foreground">Analyst reports</h3>
          <ul className="grid gap-2.5 sm:grid-cols-2">
            {decision.reports.map((r) => (
              <li key={r.analyst} className="rounded-xl border p-3.5">
                <p className="text-sm font-medium">{r.analyst}</p>
                <p className="mt-1 text-sm text-muted-foreground">{r.summary}</p>
              </li>
            ))}
          </ul>
        </li>
        {STAGES.map((stage) => {
          const turns = decision.debate.filter(stage.match);
          if (!turns.length) return null;
          return (
            <li key={stage.title}>
              <h3 className="mb-3 text-sm font-semibold text-muted-foreground">{stage.title}</h3>
              <ul className="space-y-2.5">
                {turns.map((t, i) => (
                  <Turn key={`${t.speaker}-${t.round}-${i}`} turn={t} />
                ))}
              </ul>
            </li>
          );
        })}
      </ol>
    </Panel>
  );
}

function LiveRun({ decision }: { decision: Decision }) {
  const events = useEventLog();
  const run = runFor(events.data ?? [], decision.id);
  return (
    <Panel title="The committee is deliberating">
      {run ? <CommitteeTimeline run={run} /> : <p className="text-sm text-muted-foreground">Waiting for the first analyst to report…</p>}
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
          <p className={cn("flex items-center gap-2 font-medium", risk.passed ? "text-bull" : "text-bear")}>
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

// The orchestrator does not store HCS receipts; the executor that logs them serves them per decision.
function Proof({ decision }: { decision: Decision }) {
  const fetched = useHcsRecords(decision.id);
  const records = decision.hcs.length ? decision.hcs : (fetched.data ?? []);
  return (
    <Panel title="On-chain record">
      {records.length ? (
        <ul className="space-y-3">
          {records.map((r) => (
            <li key={r.seq} className="space-y-1 text-sm">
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
              <h1 className="text-3xl font-semibold">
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
              <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_420px]">
                <Transcript decision={d} />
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
