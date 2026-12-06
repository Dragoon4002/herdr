import { ArrowUpRight, Bot } from "lucide-react";
import type { ReactNode } from "react";
import type { Holding } from "@/lib/reads";
import { usdFromE8, formatPercent } from "@/lib/format";
import { cn } from "@/lib/utils";

const SERIES = ["#1a3b42", "#c9952e", "#157a5c", "#2f6fa8", "#8c5a9e", "#b8364a", "#5b8a83"];
const CASH = "#b9c7c2";

export type Slice = { symbol: string; weight: number; color: string; valueUsd: number };

export function allocation(holdings: Holding[]): Slice[] {
  const total = holdings.reduce((s, h) => s + usdFromE8(h.valueUsd), 0);
  if (total <= 0) return [];
  let i = 0;
  return holdings
    .filter((h) => h.valueUsd > 0n)
    .map((h) => ({ symbol: h.symbol, valueUsd: usdFromE8(h.valueUsd), weight: usdFromE8(h.valueUsd) / total }))
    .sort((a, b) => b.weight - a.weight)
    .map((s) => ({ ...s, color: s.symbol === "hUSDC" ? CASH : SERIES[i++ % SERIES.length] }));
}

export function AllocationBar({ slices, className }: { slices: Slice[]; className?: string }) {
  if (slices.length === 0) {
    return <div className={cn("h-2 rounded-full bg-muted", className)} role="img" aria-label="No holdings yet" />;
  }
  const label = slices.map((s) => `${s.symbol} ${formatPercent(s.weight)}`).join(", ");
  return (
    <div className={cn("flex h-2 gap-0.5 overflow-hidden rounded-full", className)} role="img" aria-label={`Allocation: ${label}`}>
      {slices.map((s) => (
        <span key={s.symbol} className="h-full first:rounded-l-full last:rounded-r-full" style={{ width: `${Math.max(s.weight * 100, 1.5)}%`, background: s.color }} />
      ))}
    </div>
  );
}

export function AiBadge({ uaid, name }: { uaid: string; name?: string }) {
  if (!uaid) {
    return <span className="inline-flex items-center gap-1.5 rounded-full border border-dashed px-2.5 py-0.5 text-xs text-muted-foreground">No AI identity yet</span>;
  }
  return (
    <span className="inline-flex max-w-full items-center gap-1.5 rounded-full bg-brass/15 px-2.5 py-0.5 text-xs font-medium text-brass-ink" title={uaid}>
      <Bot className="size-3.5 shrink-0" aria-hidden="true" />
      <span className="truncate">{name ?? "Verified AI agent"}</span>
    </span>
  );
}

export function ExternalLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={cn("inline-flex items-center gap-0.5 underline decoration-border underline-offset-4 hover:decoration-current", className)}>
      {children}
      <ArrowUpRight className="size-3.5 shrink-0" aria-hidden="true" />
      <span className="sr-only">(opens HashScan in a new tab)</span>
    </a>
  );
}

export function Stat({ label, value, hint, className }: { label: string; value: ReactNode; hint?: ReactNode; className?: string }) {
  return (
    <div className={cn("min-w-0", className)}>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="num mt-1 font-heading text-2xl font-semibold tracking-tight">{value}</dd>
      {hint && <dd className="num mt-0.5 text-sm text-muted-foreground">{hint}</dd>}
    </div>
  );
}

export function Panel({ title, action, children, className, id }: { title: string; action?: ReactNode; children: ReactNode; className?: string; id?: string }) {
  return (
    <section aria-labelledby={id} className={cn("rounded-2xl border bg-card p-5 sm:p-6", className)}>
      <div className="mb-4 flex items-baseline justify-between gap-3">
        <h2 id={id} className="text-lg font-semibold">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}
