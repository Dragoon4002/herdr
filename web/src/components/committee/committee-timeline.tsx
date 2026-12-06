"use client";

import { Check, X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { listItem } from "@/components/motion/variants";
import { useNow } from "@/hooks/use-now";
import { stepLabel, type CommitteeRun, type CommitteeStep } from "@/lib/committee";
import { cn } from "@/lib/utils";

const STAGES = [
  ["analysts", "Analysts"],
  ["debate", "Debate"],
  ["trader", "Trader"],
  ["risk", "Risk team"],
  ["pm", "Verdict"],
] as const;

// Each voice gets a side so the debate reads at a glance: teal argues up, red argues down.
function sideOf(agent: string) {
  if (agent === "bull") return "border-bull/50 bg-bull/10 text-bull";
  if (agent === "bear") return "border-bear/50 bg-bear/10 text-bear";
  if (agent === "pm") return "border-brass/60 bg-brass/10 text-brass";
  return "border-border bg-raised text-muted-foreground";
}

const initials = (label: string) =>
  label
    .split(/[\s,-]+/)
    .filter((w) => /^[A-Za-z]/.test(w) && w !== "round")
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join("");

function StepRow({ step }: { step: CommitteeStep }) {
  const done = step.status === "done";
  const label = stepLabel(step);
  const debate = step.agent === "bull" || step.agent === "bear";
  return (
    <motion.li layout variants={listItem} initial="initial" animate="enter" className={cn("relative flex gap-3 py-2", step.agent === "bear" && "sm:pl-8")}>
      <span aria-hidden className={cn("z-10 grid size-7 shrink-0 place-items-center rounded-full border text-[0.68rem]", sideOf(step.agent))}>
        {initials(label)}
      </span>
      <div className={cn("min-w-0 flex-1", debate && "rounded-lg border bg-background/40 px-3 py-2")}>
        <p className="flex flex-wrap items-baseline gap-x-2 text-sm">
          <span>{label}</span>
          {done ? <Check aria-label="done" className="size-3 self-center text-bull" /> : <span className="text-xs text-brass">thinking</span>}
        </p>
        {done ? (
          <motion.p initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="mt-0.5 text-sm leading-relaxed break-words text-muted-foreground">
            {step.summary}
          </motion.p>
        ) : (
          <span aria-hidden className="mt-2 block h-2 w-40 max-w-full animate-pulse rounded-full bg-raised" />
        )}
      </div>
    </motion.li>
  );
}

function StageTrack({ run }: { run: CommitteeRun }) {
  const reached = new Set(run.steps.map((s) => s.stage));
  const open = new Set(run.steps.filter((s) => s.status !== "done").map((s) => s.stage));
  return (
    <ol aria-label="Committee stages" className="grid grid-cols-5 gap-1">
      {STAGES.map(([key, text]) => {
        const state = run.state === "done" || (reached.has(key) && !open.has(key)) ? "done" : open.has(key) ? "active" : "idle";
        return (
          <li key={key} className="min-w-0">
            <span
              aria-hidden
              className={cn(
                "block h-1 rounded-full",
                state === "done" ? "bg-bull" : state === "active" ? "animate-pulse bg-brass" : "bg-raised",
              )}
            />
            <span className={cn("mt-1.5 block truncate text-xs", state === "idle" ? "text-muted-foreground/60" : "text-muted-foreground")}>
              {text}
              <span className="sr-only">, {state}</span>
            </span>
          </li>
        );
      })}
    </ol>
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
  if (run.state === "done") return <p className="text-sm text-bull">Verdict: {run.verdict}</p>;
  const finished = run.steps.filter((s) => s.status === "done").length;
  return (
    <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
      <span aria-hidden className="size-1.5 animate-pulse rounded-full bg-brass" />
      <span>
        Deliberating, <span className="num">{finished} of {run.steps.length}</span> steps in
      </span>
      <span className="num ml-auto text-xs">{seconds}s</span>
    </p>
  );
}

export function CommitteeTimeline({ run }: { run: CommitteeRun }) {
  return (
    <div className="space-y-4">
      <RunStatus run={run} />
      <StageTrack run={run} />
      <ol aria-live="polite" aria-label="Committee steps" className="relative before:absolute before:top-4 before:bottom-4 before:left-3.5 before:w-px before:bg-border">
        <AnimatePresence initial={false}>
          {run.steps.map((s) => (
            <StepRow key={s.key} step={s} />
          ))}
        </AnimatePresence>
      </ol>
    </div>
  );
}
