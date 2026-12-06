"use client";

import { Clock, ShieldCheck } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { PageHeader, Panel } from "@/components/herd/panel";
import { QueryState } from "@/components/herd/query-state";
import { formatLimit } from "@/components/onboarding/risk-step";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api/client";
import { useChangeLimits, useConfirmLimit, useLimits } from "@/lib/api/queries";
import type { LimitChange, Limits } from "@/lib/api/types";
import { timeAgo } from "@/lib/format";
import { isLoosening, LIMIT_LABELS } from "@/lib/prefs";

function LimitRow({ name, value, pending }: { name: string; value: string; pending?: LimitChange }) {
  const meta = LIMIT_LABELS[name] ?? { label: name, unit: "", help: "" };
  const change = useChangeLimits();
  const [draft, setDraft] = useState(value);
  const dirty = draft !== value && draft.trim() !== "";
  const loosening = dirty && isLoosening(name, value, draft);
  const inputId = `limit-${name}`;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    change.mutate(
      { [name]: draft },
      {
        onSuccess: () => toast.success(loosening ? `${meta.label}: waiting for your confirmation.` : `${meta.label} tightened to ${formatLimit(name, draft)}.`),
        onError: (err) => toast.error(errorMessage(err)),
      },
    );
  };

  return (
    <li className="grid gap-3 border-b px-4 py-4 last:border-0 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
      <div className="min-w-0">
        <label htmlFor={inputId} className="font-medium">
          {meta.label}
        </label>
        <p className="mt-0.5 text-sm text-muted-foreground">{meta.help}</p>
        {pending && (
          <p className="mt-1 flex items-center gap-1.5 text-xs text-brass">
            <Clock aria-hidden className="size-3.5" /> Loosening to {formatLimit(name, pending.new)} is waiting for confirmation
          </p>
        )}
      </div>
      <form onSubmit={submit} className="flex items-center gap-2">
        <Input id={inputId} inputMode="decimal" className="num h-9 w-28 text-right" value={draft} onChange={(e) => setDraft(e.target.value)} />
        <span className="w-8 text-sm text-muted-foreground">{meta.unit === "p" ? "" : meta.unit}</span>
        <Button type="submit" variant={!dirty ? "ghost" : loosening ? "outline" : "default"} className="h-9 w-28" disabled={!dirty || change.isPending}>
          {!dirty ? "Saved" : loosening ? "Request" : "Tighten"}
        </Button>
      </form>
    </li>
  );
}

function PendingChanges({ pending }: { pending: LimitChange[] }) {
  const confirm = useConfirmLimit();
  if (!pending.length) return null;
  return (
    <Panel title="Waiting for your confirmation" className="border-brass/40">
      <p className="mb-3 text-sm text-muted-foreground">Loosening a limit never applies on its own, even when you or your agent asked for it.</p>
      <ul className="space-y-2">
        {pending.map((p) => {
          const label = LIMIT_LABELS[p.key]?.label ?? p.key;
          return (
            <li key={p.id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-raised px-3 py-2.5">
              <span className="text-sm">
                <span className="font-medium">{label}</span> {formatLimit(p.key, p.old)} → {formatLimit(p.key, p.new)}
                <span className="ml-2 text-xs text-muted-foreground">
                  asked by {p.by} {timeAgo(p.created_at)}
                </span>
              </span>
              <Button
                size="sm"
                disabled={confirm.isPending}
                aria-label={`Confirm ${label} ${formatLimit(p.key, p.new)}`}
                onClick={() => confirm.mutate(p.id, { onSuccess: () => toast.success(`${label} is now ${formatLimit(p.key, p.new)}.`), onError: (e) => toast.error(errorMessage(e)) })}
              >
                Confirm
              </Button>
            </li>
          );
        })}
      </ul>
    </Panel>
  );
}

function LimitsBody({ data }: { data: Limits }) {
  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)] xl:items-start">
      <Panel title="Risk gate" bodyClassName="p-0">
        <ul>
          {Object.entries(data.limits).map(([name, value]) => (
            <LimitRow key={`${name}:${value}`} name={name} value={value} pending={data.pending.find((p) => p.key === name)} />
          ))}
        </ul>
      </Panel>
      <div className="space-y-6">
        <PendingChanges pending={data.pending} />
        <aside className="flex gap-3 rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
          <ShieldCheck aria-hidden className="mt-0.5 size-5 shrink-0 text-bull" />
          <p>
            Tightening applies the moment you save. Loosening waits until you confirm it here, so neither a bad prompt nor a confused agent can widen the
            limits it trades under.
          </p>
        </aside>
      </div>
    </div>
  );
}

export function LimitsView() {
  const limits = useLimits();
  return (
    <>
      <PageHeader title="Limits" description="The risk gate checks every trade against these, whoever proposed it: you, a strategy, the committee or your own agent." />
      <QueryState query={limits} label="limits">
        {(data) => <LimitsBody data={data} />}
      </QueryState>
    </>
  );
}
