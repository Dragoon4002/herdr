"use client";

import { Check, Loader2, X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { listItem } from "@/components/motion/variants";
import { useNow } from "@/hooks/use-now";
import { stepLabel, type CommitteeRun, type CommitteeStep } from "@/lib/committee";
import { cn } from "@/lib/utils";

const STAGE_TEXT: Record<string, string> = {
  analysts: "Analysts",
  debate: "Debate",
  trader: "Trader",
  risk: "Risk team",
  pm: "Verdict",
};

function StepRow({ step }: { step: CommitteeStep }) {
  const done = step.status === "done";
  return (
    <motion.li layout variants={listItem} initial="initial" animate="enter" className="relative flex gap-3 pb-3 last:pb-0">
      <span
        aria-hidden
        className={cn(
          "z-10 mt-0.5 grid size-5 shrink-0 place-items-center rounded-full border bg-card",
          done ? "border-bull/60 text-bull" : "border-brass/60 text-brass",
        )}
      >
        {done ? <Check className="size-3" /> : <Loader2 className="size-3 animate-spin" />}
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-baseline gap-x-2 text-sm">
          <span className="font-medium">{stepLabel(step)}</span>
          <span className="text-xs text-muted-foreground">{STAGE_TEXT[step.stage] ?? step.stage}</span>
        </p>
        {done ? (
          <motion.p initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="mt-0.5 text-sm break-words text-muted-foreground">
            {step.summary}
          </motion.p>
        ) : (
          <p className="mt-0.5 text-sm text-muted-foreground/70">Thinking…</p>
        )}
      </div>
    </motion.li>
  );
}

function RunStatus({ run }: { run: CommitteeRun }) {
  const now = useNow();
  const seconds = Math.max(0, Math.round((now - Date.parse(run.startedAt)) / 1000));
  if (run.state === "failed") {
    return (
      <p role="alert" className="flex items-center gap-2 text-sm text-bear">
        <X aria-hidden className="size-4" /> The run failed: {run.error}
      </p>
    );
  }
  if (run.state === "done") return <p className="text-sm font-medium text-bull">Verdict: {run.verdict}</p>;
  const finished = run.steps.filter((s) => s.status === "done").length;
  return (
    <p role="status" className="flex items-center gap-2 text-sm text-brass">
      <span aria-hidden className="size-2 animate-pulse rounded-full bg-brass" />
      Deliberating, {finished} of {run.steps.length} steps in, <span className="num">{seconds}s</span>
    </p>
  );
}

export function CommitteeTimeline({ run }: { run: CommitteeRun }) {
  return (
    <div className="space-y-4">
      <RunStatus run={run} />
      <ol aria-live="polite" aria-label="Committee steps" className="relative before:absolute before:top-2 before:bottom-2 before:left-2.5 before:w-px before:bg-border">
        <AnimatePresence initial={false}>
          {run.steps.map((s) => (
            <StepRow key={s.key} step={s} />
          ))}
        </AnimatePresence>
      </ol>
    </div>
  );
}
