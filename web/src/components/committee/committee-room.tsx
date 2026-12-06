"use client";

import { Loader2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { AssetMark } from "@/components/herd/signals";
import { useNow } from "@/hooks/use-now";
import { ApiError, errorMessage } from "@/lib/api/client";
import { useDecision, useDecisions, useEventLog, useHTokens, useRunCommittee } from "@/lib/api/queries";
import type { DecisionSummary, HToken } from "@/lib/api/types";
import { committeeRuns, isActive, runFor, settle } from "@/lib/committee";
import { messagesOf, transcriptOf } from "@/lib/transcript";
import { cn } from "@/lib/utils";
import { ForecastChart } from "@/components/forecast/forecast-chart";
import { AgentChat } from "./agent-chat";
import { DecisionOutcome } from "./live-committee";

const CASH = "hUSDC";
const SESSION_LIMIT = 20;
// A run publishes its first step within seconds; silence this long means it never started (e.g. a backend restart).
const START_TIMEOUT_MS = 45_000;
const tradeKind = (t: HToken) => (t.kind === "crypto" ? "crypto" : "stock");
const timeOf = (iso: string) => new Date(iso).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });

function TokenPicker({ tokens, selected, onToggle }: { tokens: HToken[]; selected: string[]; onToggle: (s: string) => void }) {
  return (
    <ul aria-label="Tokens" className="flex flex-wrap gap-2">
      {tokens.map((t) => {
        const on = selected.includes(t.symbol);
        return (
          <li key={t.symbol}>
            <button
              type="button"
              aria-pressed={on}
              onClick={() => onToggle(t.symbol)}
              className={cn(
                "inline-flex h-9 items-center gap-2 rounded-full border pr-3.5 pl-1.5 text-sm transition-colors",
                on ? "border-brass/50 bg-brass/10 text-foreground" : "text-muted-foreground hover:border-white/20 hover:text-foreground",
              )}
            >
              <AssetMark symbol={t.symbol} size="sm" />
              {t.symbol}
            </button>
          </li>
        );
      })}
    </ul>
  );
}

function Convene({ onConvened }: { onConvened: (assets: string[]) => void }) {
  const tokens = (useHTokens().data ?? []).filter((t) => t.symbol !== CASH);
  const trigger = useRunCommittee();
  const [selected, setSelected] = useState<string[]>([]);
  const toggle = (s: string) => setSelected((prev) => (prev.includes(s) ? prev.filter((x) => x !== s) : [...prev, s]));
  const convene = () => {
    for (const t of tokens.filter((x) => selected.includes(x.symbol))) {
      trigger.mutate(
        { asset: t.symbol, kind: tradeKind(t) },
        { onError: (err) => !(err instanceof ApiError && err.code === "asset_running") && toast.error(`${t.symbol}: ${errorMessage(err)}`) },
      );
    }
    onConvened(selected);
    setSelected([]);
  };
  return (
    <section className="space-y-4 rounded-3xl border bg-card/50 p-5">
      <TokenPicker tokens={tokens} selected={selected} onToggle={toggle} />
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">{selected.length ? `${selected.length} selected` : "Select one or more tokens"}</p>
        <button type="button" disabled={!selected.length} onClick={convene} className="h-9 rounded-full bg-foreground px-4 text-sm text-background transition-opacity disabled:opacity-30">
          Convene committee
        </button>
      </div>
    </section>
  );
}

function SessionList({ sessions, current, running, onSelect }: { sessions: DecisionSummary[]; current?: number; running: Set<number>; onSelect: (id: number) => void }) {
  if (!sessions.length) return <p className="text-sm text-muted-foreground">No sessions yet.</p>;
  return (
    <ul aria-label="Committee sessions" className="space-y-0.5">
      {sessions.map((s) => (
        <li key={s.id}>
          <button
            type="button"
            aria-current={s.id === current ? "true" : undefined}
            onClick={() => onSelect(s.id)}
            className={cn("flex w-full items-center gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors", s.id === current ? "bg-raised" : "hover:bg-white/[0.04]")}
          >
            <AssetMark symbol={s.asset} size="sm" />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm">{s.asset}</span>
              <span className="block text-xs text-muted-foreground">{timeOf(s.created_at)}</span>
            </span>
            {running.has(s.id) ? <Loader2 aria-label="Running" className="size-3.5 animate-spin text-brass" /> : <span className="text-xs text-muted-foreground">{s.verdict}</span>}
          </button>
        </li>
      ))}
    </ul>
  );
}

function Conversation({ id }: { id: number }) {
  const events = useEventLog();
  const decision = useDecision(String(id));
  const live = runFor(events.data ?? [], id);
  const run = live && settle(live, decision.data);
  const done = decision.data && decision.data.state !== "running";
  if (done && decision.data) {
    return (
      <div className="space-y-8">
        <AgentChat messages={transcriptOf(decision.data)} />
        {decision.data.forecast && <ForecastChart asset={decision.data.verdict.asset} forecast={decision.data.forecast} />}
        {decision.data.state === "failed" ? <p className="text-sm text-bear">The committee stopped before a verdict.</p> : <DecisionOutcome decisionId={id} />}
      </div>
    );
  }
  if (!run?.steps.length) return <p className="py-10 text-center text-muted-foreground">The committee is sitting down…</p>;
  return <AgentChat messages={messagesOf(run)} live />;
}

export function CommitteeRoom() {
  const events = useEventLog();
  const sessions = (useDecisions().data ?? []).slice(0, SESSION_LIMIT);
  const now = useNow(5_000);
  const [picked, setPicked] = useState<number>();
  const [waitingFor, setWaitingFor] = useState<{ asset: string; after: number; at: number }>();

  const runs = committeeRuns(events.data ?? []);
  const running = new Set(runs.filter((r) => isActive(r, now)).map((r) => r.decisionId));
  const started = waitingFor && runs.find((r) => r.asset === waitingFor.asset && r.decisionId > waitingFor.after);
  const stalled = !!waitingFor && !started && now - waitingFor.at > START_TIMEOUT_MS;
  const current = picked ?? started?.decisionId ?? (waitingFor ? undefined : sessions[0]?.id);

  const onConvened = (assets: string[]) => {
    setPicked(undefined);
    setWaitingFor({ asset: assets[0], at: Date.now(), after: Math.max(0, ...runs.map((r) => r.decisionId), ...sessions.map((s) => s.id)) });
  };

  return (
    <div className="mx-auto max-w-6xl space-y-8 py-8">
      <header className="space-y-2">
        <h1 className="text-3xl font-light tracking-tight">Committee</h1>
        <p className="max-w-[60ch] text-muted-foreground">Pick tokens. Analysts, a bull and a bear, three risk voices and a portfolio manager debate each one in parallel.</p>
      </header>
      <Convene onConvened={onConvened} />
      <div className="grid gap-8 lg:grid-cols-[16rem_minmax(0,1fr)]">
        <aside className="lg:sticky lg:top-20 lg:self-start">
          <h2 className="mb-2 px-2.5 text-sm text-muted-foreground">Sessions</h2>
          <SessionList sessions={sessions} current={current} running={running} onSelect={setPicked} />
        </aside>
        <section aria-live="polite" className="min-w-0">
          {current ? (
            <Conversation key={current} id={current} />
          ) : stalled ? (
            <div className="space-y-3 py-10 text-center">
              <p className="text-bear">The {waitingFor?.asset} committee never started. The backend may have restarted.</p>
              <button type="button" onClick={() => setWaitingFor(undefined)} className="text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground">
                Dismiss and convene again
              </button>
            </div>
          ) : (
            <p className="py-10 text-center text-muted-foreground">The committee is sitting down…</p>
          )}
        </section>
      </div>
    </div>
  );
}
