"use client";

import { Loader2 } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { useState } from "react";
import { toast } from "sonner";
import { AssetMark } from "@/components/herd/signals";
import { useNow } from "@/hooks/use-now";
import { ApiError, errorMessage } from "@/lib/api/client";
import { useDecision, useEventLog, useHTokens, useRunCommittee } from "@/lib/api/queries";
import type { HToken } from "@/lib/api/types";
import { isActive, latestRun, settle, stepLabel, type CommitteeRun, type CommitteeStep } from "@/lib/committee";
import { cn } from "@/lib/utils";
import { AgentAvatar } from "./agent-avatar";
import { DecisionOutcome } from "./live-committee";

const CASH = "hUSDC";
const tradeKind = (t: HToken) => (t.kind === "crypto" ? "crypto" : "stock");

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

function Typing() {
  return (
    <span aria-label="Thinking" className="inline-flex gap-1 py-1">
      {[0, 1, 2].map((i) => (
        <motion.span key={i} className="size-1.5 rounded-full bg-muted-foreground" animate={{ opacity: [0.3, 1, 0.3] }} transition={{ duration: 1, repeat: Infinity, delay: i * 0.15 }} />
      ))}
    </span>
  );
}

// Bear speaks from the right so the debate reads as two sides of a table.
function Message({ step }: { step: CommitteeStep }) {
  const right = step.agent === "bear";
  return (
    <motion.li initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} className={cn("flex items-start gap-3", right && "flex-row-reverse")}>
      <AgentAvatar agent={step.agent} />
      <div className={cn("max-w-[75%] min-w-0", right && "text-right")}>
        <p className="text-xs text-muted-foreground">{stepLabel(step)}</p>
        <div className={cn("mt-1 rounded-2xl bg-card px-4 py-2.5 text-[0.95rem] leading-relaxed", right ? "rounded-tr-sm" : "rounded-tl-sm", step.agent === "pm" && "ring-1 ring-brass/40")}>
          {step.status === "done" ? step.summary || "Done." : <Typing />}
        </div>
      </div>
    </motion.li>
  );
}

function Conversation({ run }: { run: CommitteeRun }) {
  return (
    <div className="space-y-6">
      <ol className="space-y-5">
        <AnimatePresence initial={false}>
          {run.steps.map((s) => (
            <Message key={s.key} step={s} />
          ))}
        </AnimatePresence>
      </ol>
      {run.state === "failed" && <p className="text-sm text-bear">The committee stopped: {run.error}</p>}
      {run.state === "done" && <DecisionOutcome decisionId={run.decisionId} />}
    </div>
  );
}

function useRoomRun(asset: string) {
  const events = useEventLog();
  const latest = latestRun(events.data ?? [], asset);
  const decision = useDecision(latest ? String(latest.decisionId) : "");
  return latest && settle(latest, decision.data);
}

function RoomTab({ asset, active, onSelect }: { asset: string; active: boolean; onSelect: () => void }) {
  const run = useRoomRun(asset);
  const now = useNow(5_000);
  const busy = !!run && isActive(run, now);
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onSelect}
      className={cn("inline-flex h-9 items-center gap-2 rounded-full px-3 text-sm transition-colors", active ? "bg-raised text-foreground" : "text-muted-foreground hover:text-foreground")}
    >
      {asset}
      {busy ? <Loader2 aria-label="Running" className="size-3.5 animate-spin text-brass" /> : run?.verdict && <span className="text-xs text-muted-foreground">{run.verdict.split(",")[0]}</span>}
    </button>
  );
}

function Room({ asset }: { asset: string }) {
  const run = useRoomRun(asset);
  if (!run) return <p className="py-10 text-center text-muted-foreground">Waiting for the committee to sit down on {asset}…</p>;
  return <Conversation run={run} />;
}

export function CommitteeRoom() {
  const tokens = (useHTokens().data ?? []).filter((t) => t.symbol !== CASH);
  const trigger = useRunCommittee();
  const [selected, setSelected] = useState<string[]>([]);
  const [rooms, setRooms] = useState<string[]>([]);
  const [current, setCurrent] = useState<string>();

  const toggle = (s: string) => setSelected((prev) => (prev.includes(s) ? prev.filter((x) => x !== s) : [...prev, s]));
  const convene = () => {
    for (const t of tokens.filter((x) => selected.includes(x.symbol))) {
      trigger.mutate(
        { asset: t.symbol, kind: tradeKind(t) },
        { onError: (err) => !(err instanceof ApiError && err.code === "asset_running") && toast.error(`${t.symbol}: ${errorMessage(err)}`) },
      );
    }
    setRooms((prev) => [...new Set([...selected, ...prev])]);
    setCurrent(selected[0]);
    setSelected([]);
  };

  return (
    <div className="mx-auto max-w-4xl space-y-10 py-8">
      <header className="space-y-2">
        <h1 className="text-3xl font-light tracking-tight">Committee</h1>
        <p className="max-w-[60ch] text-muted-foreground">Pick tokens. Analysts, a bull and a bear, three risk voices and a portfolio manager debate each one in parallel.</p>
      </header>
      <section className="space-y-4 rounded-3xl border bg-card/50 p-5">
        <TokenPicker tokens={tokens} selected={selected} onToggle={toggle} />
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground">{selected.length ? `${selected.length} selected` : "Select one or more tokens"}</p>
          <button
            type="button"
            disabled={!selected.length}
            onClick={convene}
            className="h-9 rounded-full bg-foreground px-4 text-sm text-background transition-opacity disabled:opacity-30"
          >
            Convene committee
          </button>
        </div>
      </section>
      {rooms.length > 0 && (
        <section className="space-y-6">
          <div role="tablist" aria-label="Committee rooms" className="flex flex-wrap gap-1">
            {rooms.map((a) => (
              <RoomTab key={a} asset={a} active={a === current} onSelect={() => setCurrent(a)} />
            ))}
          </div>
          {current && <Room key={current} asset={current} />}
        </section>
      )}
    </div>
  );
}
