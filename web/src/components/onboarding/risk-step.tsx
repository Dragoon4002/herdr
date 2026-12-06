"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useChangeLimits } from "@/lib/api/queries";
import { LIMIT_LABELS, RISK_PRESETS, type RiskPreset } from "@/lib/prefs";
import { cn } from "@/lib/utils";
import { FieldError, StepFrame } from "./step-frame";

export const formatLimit = (key: string, value: string | null) => {
  if (value == null) return "default";
  const unit = LIMIT_LABELS[key]?.unit;
  if (unit === "$") return `$${value}`;
  if (unit === "bps") return `${Number(value) / 100}%`;
  if (unit === "s") return `${Math.round(Number(value) / 60)} min`;
  return value;
};

const SHOWN = ["risk_per_trade_bps", "per_trade_usd", "per_day_usd", "approval_above_usd", "drawdown_kill_bps"];

export function RiskStep({ onDone }: { onDone: () => void }) {
  const [preset, setPreset] = useState<RiskPreset["id"]>("balanced");
  const change = useChangeLimits();
  const chosen = RISK_PRESETS.find((p) => p.id === preset)!;

  return (
    <StepFrame
      title="How much risk is right for you?"
      description="Pick a starting point. The risk gate enforces these on every trade, and you can tighten or loosen each one later on the Limits page."
      footer={
        <Button className="h-10 px-5" disabled={change.isPending} onClick={() => change.mutate(chosen.limits, { onSuccess: onDone })}>
          {change.isPending ? "Saving…" : `Use ${chosen.name}`}
        </Button>
      }
    >
      <fieldset className="grid max-w-4xl gap-3 md:grid-cols-3">
        <legend className="sr-only">Risk preset</legend>
        {RISK_PRESETS.map((p) => (
          <label
            key={p.id}
            className={cn(
              "flex cursor-pointer flex-col rounded-xl border p-4 transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring",
              preset === p.id ? "border-brass bg-brass/5" : "hover:border-foreground/30",
            )}
          >
            <input type="radio" name="preset" value={p.id} checked={preset === p.id} onChange={() => setPreset(p.id)} className="sr-only" />
            <span className="font-heading text-lg font-semibold">{p.name}</span>
            <span className="mt-1 text-sm text-muted-foreground">{p.blurb}</span>
            <dl className="mt-4 space-y-1.5 text-sm">
              {SHOWN.map((k) => (
                <div key={k} className="flex justify-between gap-3">
                  <dt className="text-muted-foreground">{LIMIT_LABELS[k].label}</dt>
                  <dd className="num font-medium">{formatLimit(k, p.limits[k])}</dd>
                </div>
              ))}
            </dl>
          </label>
        ))}
      </fieldset>
      {change.isError && <FieldError id="risk-error">{errorMessage(change.error)}</FieldError>}
    </StepFrame>
  );
}
