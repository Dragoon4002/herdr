"use client";

import { Check, Fingerprint, Landmark, Loader2, Rocket } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { ErrorBlock, SkeletonRows } from "@/components/herd/query-state";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useCreateFund, useHTokens } from "@/lib/api/queries";
import type { HToken } from "@/lib/api/types";
import { AssetMark } from "@/components/herd/signals";
import { cn } from "@/lib/utils";

const GROUPS = [
  { kind: "crypto", label: "Crypto" },
  { kind: "stock", label: "Stocks" },
  { kind: "index", label: "Index" },
] as const;

const STEPS = [
  { label: "Registering AI identity on Hedera (HCS-14)", icon: Fingerprint },
  { label: "Deploying vault", icon: Landmark },
  { label: "Done", icon: Rocket },
];

// The backend does both on-chain steps in one call; the identity step usually finishes first.
const IDENTITY_STEP_MS = 1600;
const DEFAULT_TVL_CAP = "100000";
const DEFAULT_MAX_TRADE_PCT = "20";

function AssetPicker({ tokens, selected, onToggle }: { tokens: HToken[]; selected: Set<string>; onToggle: (symbol: string) => void }) {
  return (
    <div className="space-y-4">
      {GROUPS.map((g) => {
        const group = tokens.filter((t) => t.kind === g.kind);
        if (!group.length) return null;
        return (
          <fieldset key={g.kind}>
            <legend className="mb-2 text-sm text-muted-foreground">{g.label}</legend>
            <div className="flex flex-wrap gap-2">
              {group.map((t) => {
                const on = selected.has(t.symbol);
                return (
                  <button
                    key={t.symbol}
                    type="button"
                    aria-pressed={on}
                    onClick={() => onToggle(t.symbol)}
                    className={cn(
                      "inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-full border px-3 text-sm transition-colors",
                      on ? "border-brass bg-brass/10 text-foreground" : "bg-raised text-muted-foreground hover:border-foreground/40 hover:text-foreground",
                    )}
                  >
                    <Check aria-hidden className={cn("size-3.5 text-brass", !on && "invisible")} />
                    <AssetMark symbol={t.symbol} size="xs" />
                    {t.symbol}
                  </button>
                );
              })}
            </div>
          </fieldset>
        );
      })}
    </div>
  );
}

function Progress({ step, failed }: { step: number; failed: boolean }) {
  return (
    <ol aria-label="Fund deployment progress" className="space-y-3">
      {STEPS.map(({ label, icon: Icon }, i) => {
        const done = i < step || step === STEPS.length - 1;
        const active = i === step && !done;
        return (
          <li key={label} className="flex items-center gap-3" aria-current={active ? "step" : undefined}>
            <span
              className={cn(
                "grid size-9 shrink-0 place-items-center rounded-full border",
                done && "border-bull/50 bg-bull/10 text-bull",
                active && !failed && "border-brass bg-brass/10 text-brass",
                active && failed && "border-bear/50 bg-bear/10 text-bear",
                !done && !active && "text-muted-foreground",
              )}
            >
              {done ? <Check aria-hidden className="size-4" /> : active && !failed ? <Loader2 aria-hidden className="size-4 animate-spin" /> : <Icon aria-hidden className="size-4" />}
            </span>
            <span className={cn("text-sm", (done || active) && "", !done && !active && "text-muted-foreground")}>{label}</span>
          </li>
        );
      })}
    </ol>
  );
}

function useDeployStep(pending: boolean, success: boolean) {
  const [identityDone, setIdentityDone] = useState(false);
  useEffect(() => {
    if (!pending) return;
    const timer = setTimeout(() => setIdentityDone(true), IDENTITY_STEP_MS);
    return () => {
      clearTimeout(timer);
      setIdentityDone(false);
    };
  }, [pending]);
  if (success) return 2;
  return identityDone ? 1 : 0;
}

interface WizardProps {
  onStarted?: () => void;
  onFinished?: () => void;
  onCancel?: () => void;
}

export function CreateFundWizard({ onStarted, onFinished, onCancel }: WizardProps) {
  const tokens = useHTokens();
  const create = useCreateFund();
  const [picked, setPicked] = useState<Set<string> | null>(null);
  const tradable = tokens.data?.filter((t) => t.kind !== "stable") ?? [];
  const selected = picked ?? new Set(tradable.map((t) => t.symbol));
  const step = useDeployStep(create.isPending, create.isSuccess);
  const started = !create.isIdle;

  const toggle = (symbol: string) => {
    const next = new Set(selected);
    if (!next.delete(symbol)) next.add(symbol);
    setPicked(next);
  };

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    onStarted?.();
    create.mutate({
      name: String(form.get("name")).trim(),
      symbol: String(form.get("symbol")).trim().toUpperCase(),
      allowedAssets: [...selected],
      tvlCap: String(form.get("tvlCap")),
      maxTradeBps: Math.round(Number(form.get("maxTrade")) * 100),
    });
  };

  return (
    <section aria-labelledby="create-fund-title" className="mx-auto max-w-3xl">
      <div className="mb-6">
        <h1 id="create-fund-title" className="text-3xl font-normal sm:text-[2.1rem]">
          Create your fund
        </h1>
        <p className="mt-1.5 max-w-[62ch] text-muted-foreground">
          Investors deposit hUSDC into a vault on Hedera testnet. Your AI trades inside it but can never withdraw, and every decision is written to HCS.
        </p>
      </div>
      {started ? (
        <div className="rounded-xl border bg-card p-5 sm:p-6">
          <Progress step={step} failed={create.isError} />
          <div aria-live="polite" className="mt-5">
            {create.isError && (
              <div className="space-y-3">
                <ErrorBlock label="your fund" error={create.error} />
                <Button variant="outline" onClick={() => create.reset()}>
                  Back to the form
                </Button>
              </div>
            )}
            {create.isSuccess && (
              <div className="flex flex-wrap items-center gap-3">
                <p className="text-sm">
                  <span className="">{create.data.name}</span> is live. Share the vault with investors to take deposits.
                </p>
                <Button onClick={onFinished}>Open fund dashboard</Button>
              </div>
            )}
          </div>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-5 rounded-xl border bg-card p-5 sm:p-6">
          <div className="grid gap-4 sm:grid-cols-[1fr_180px]">
            <div className="space-y-1.5">
              <Label htmlFor="fund-name">Fund name</Label>
              <Input id="fund-name" name="name" required maxLength={48} autoComplete="off" placeholder="Herdr Alpha" />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="fund-symbol">Share symbol</Label>
              <Input
                id="fund-symbol"
                name="symbol"
                required
                pattern="[A-Za-z0-9]{2,8}"
                title="2 to 8 letters or digits"
                autoComplete="off"
                placeholder="HALPHA"
                className="uppercase"
              />
            </div>
          </div>
          <div>
            <p className="mb-1 text-sm">Allowed assets</p>
            <p className="mb-3 text-sm text-muted-foreground">The AI can only trade what you pick here. hUSDC cash is always allowed.</p>
            {tokens.isPending ? (
              <SkeletonRows rows={2} />
            ) : tokens.isError ? (
              <ErrorBlock label="tradable tokens" error={tokens.error} onRetry={() => tokens.refetch()} />
            ) : (
              <AssetPicker tokens={tradable} selected={selected} onToggle={toggle} />
            )}
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-1.5">
              <Label htmlFor="fund-tvl">Deposit cap (hUSDC)</Label>
              <Input id="fund-tvl" name="tvlCap" type="number" inputMode="numeric" min={1} step={1} required defaultValue={DEFAULT_TVL_CAP} />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="fund-max-trade">Largest single trade (% of NAV)</Label>
              <Input id="fund-max-trade" name="maxTrade" type="number" inputMode="decimal" min={1} max={100} step={0.5} required defaultValue={DEFAULT_MAX_TRADE_PCT} />
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-end gap-2 border-t pt-4">
            {onCancel && (
              <Button type="button" variant="ghost" onClick={onCancel}>
                Cancel
              </Button>
            )}
            <Button type="submit" disabled={!selected.size || tokens.isPending}>
              <Rocket aria-hidden /> Deploy fund
            </Button>
          </div>
          {!selected.size && !tokens.isPending && <p className="text-right text-sm text-bear">Pick at least one asset.</p>}
        </form>
      )}
    </section>
  );
}
