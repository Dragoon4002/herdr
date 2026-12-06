"use client";

import { CheckCircle2, Gavel, Loader2, ShieldX } from "lucide-react";
import Link from "next/link";
import { useState, type ReactNode } from "react";
import { toast } from "sonner";
import { VerdictCard } from "@/components/chat/verdict-card";
import { Panel } from "@/components/herd/panel";
import { ExecuteDecision } from "@/components/trade/execute-decision";
import { RiskChecks } from "@/components/trade/risk-checks";
import { Button } from "@/components/ui/button";
import { useNow } from "@/hooks/use-now";
import { ApiError, errorMessage } from "@/lib/api/client";
import { useDecision, useEventLog, useRunCommittee } from "@/lib/api/queries";
import type { RiskResult } from "@/lib/api/types";
import { isActive, latestRun, settle, type CommitteeRun } from "@/lib/committee";
import { CommitteeTimeline } from "./committee-timeline";

// A run that never reserves a decision (snapshot or LLM setup failed) stops looking busy after this.
const START_GRACE_MS = 60_000;

type Kind = "crypto" | "stock";

export function useCommitteeRun(asset: string) {
  const events = useEventLog();
  const now = useNow();
  const latest = latestRun(events.data ?? [], asset);
  const decision = useDecision(latest ? String(latest.decisionId) : "");
  const run = latest && settle(latest, decision.data);
  const [requested, setRequested] = useState<{ at: number; after: number } | null>(null);
  const waiting = !!requested && (run?.decisionId ?? 0) <= requested.after && now - requested.at < START_GRACE_MS;
  const busy = waiting || (!!run && isActive(run, now));
  const markRequested = () => setRequested({ at: Date.now(), after: run?.decisionId ?? 0 });
  return { run, waiting, busy, markRequested };
}

export function RunCommitteeButton({ asset, kind, busy, onStarted }: { asset: string; kind: Kind; busy: boolean; onStarted: () => void }) {
  const trigger = useRunCommittee();
  const start = () =>
    trigger.mutate(
      { asset, kind },
      {
        onSuccess: onStarted,
        onError: (err) => {
          if (err instanceof ApiError && err.code === "asset_running") {
            toast.warning(`The committee is already looking at ${asset}`);
            onStarted();
          } else toast.error(`Couldn’t start the committee: ${errorMessage(err)}`);
        },
      },
    );
  const running = busy || trigger.isPending;
  return (
    <Button className="h-9 gap-2" disabled={running} onClick={start}>
      {running ? <Loader2 aria-hidden className="size-4 animate-spin" /> : <Gavel aria-hidden className="size-4" />}
      {running ? "Committee running…" : "Run committee now"}
    </Button>
  );
}

// Executing refetches the decision, which then carries the gate's answer; show it instead of letting the button vanish silently.
function GateOutcome({ risk }: { risk: RiskResult }) {
  return (
    <div className="space-y-2 rounded-xl border bg-card px-4 py-3">
      {risk.passed ? (
        <p role="status" className="flex flex-wrap items-center gap-2 text-sm text-bull">
          <CheckCircle2 aria-hidden className="size-4" /> Executed. See it on the
          <Link href="/orders" className="underline underline-offset-4">
            orders page
          </Link>
        </p>
      ) : (
        <>
          <p role="alert" className="flex items-center gap-2 text-sm text-bear">
            <ShieldX aria-hidden className="size-4" /> Not executed: {risk.reason ?? "the risk gate denied it"}
          </p>
          {risk.checks.length > 0 && <RiskChecks risk={risk} />}
        </>
      )}
    </div>
  );
}

export function DecisionOutcome({ decisionId, debateLink = true }: { decisionId: number; debateLink?: boolean }) {
  const decision = useDecision(String(decisionId));
  const d = decision.data;
  if (!d || d.state !== "done") return null;
  const executable = !!d.action && !d.risk_result;
  return (
    <div className="space-y-3">
      <VerdictCard verdict={d.verdict} debateLink={debateLink} />
      {executable && (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-xl border bg-card px-4 py-3">
          <p className="text-sm text-muted-foreground">{d.verdict.manual ? "Place this order?" : "Act on this verdict?"} The risk gate still checks it.</p>
          <ExecuteDecision decisionId={d.id} allowDismiss={false} />
        </div>
      )}
      {d.risk_result && <GateOutcome risk={d.risk_result} />}
    </div>
  );
}

function RunBody({ run, waiting, asset }: { run?: CommitteeRun; waiting: boolean; asset: string }) {
  if (waiting) {
    return (
      <p role="status" className="flex items-center gap-2 text-sm text-brass">
        <Loader2 aria-hidden className="size-4 animate-spin" /> Gathering the market snapshot and Kronos forecast…
      </p>
    );
  }
  if (!run) return <p className="text-sm text-muted-foreground">Ask the full committee for a fresh view on {asset}. Nothing trades until you press Execute.</p>;
  // Once settled, the verdict card links to the full debate; repeating every step here doubled the column's height.
  if (run.state === "done") return <DecisionOutcome decisionId={run.decisionId} />;
  return (
    <div className="space-y-4">
      <CommitteeTimeline run={run} />
      <Link href={`/decisions/${run.decisionId}`} className="inline-block text-sm text-brass hover:underline">
        Open decision #{run.decisionId}
      </Link>
    </div>
  );
}

export function LiveCommittee({ asset, kind, picker }: { asset: string; kind: Kind; picker?: ReactNode }) {
  const { run, waiting, busy, markRequested } = useCommitteeRun(asset);
  return (
    <Panel title="Committee" actions={<RunCommitteeButton asset={asset} kind={kind} busy={busy} onStarted={markRequested} />}>
      {picker}
      <RunBody run={run} waiting={waiting} asset={asset} />
    </Panel>
  );
}

// Chat's committee tool runs inside the turn; its steps arrive on the event stream like any other run.
export function ChatCommitteeProgress({ asset }: { asset: string }) {
  const events = useEventLog();
  const now = useNow();
  const run = latestRun(events.data ?? [], asset);
  if (!run || !isActive(run, now)) return null;
  return (
    <div className="max-w-2xl rounded-xl border bg-card p-4">
      <p className="mb-3 text-xs text-muted-foreground">Committee on {asset}, decision #{run.decisionId}</p>
      <CommitteeTimeline run={run} />
    </div>
  );
}
