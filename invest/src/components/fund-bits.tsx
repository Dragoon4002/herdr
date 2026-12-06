import { ArrowUpRight, Bot } from "lucide-react";
import type { ReactNode } from "react";
import type { Holding } from "@/lib/reads";
import { usdFromE8, formatPercent } from "@/lib/format";
import { cn } from "@/lib/utils";

const SERIES = ["var(--primary)", "var(--chart-1)", "var(--chart-2)", "var(--warning)", "var(--chart-3)", "var(--chart-4)"];
const CASH = "var(--chart-5)";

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
    <span className="inline-flex max-w-full items-center gap-1.5 rounded-full bg-secondary py-0.5 pl-1.5 pr-2.5 text-[11px] text-foreground" title={uaid}>
      <Bot className="size-3.5 shrink-0 text-primary" aria-hidden="true" />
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

const TOKEN_LOGOS: Record<string, string> = {
  USDC: "usdc.svg", HBAR: "hbar.svg", BTC: "btc.svg", ETH: "eth.svg", SOL: "sol.svg",
  NVDA: "nvda.png", AAPL: "aapl.png", TSLA: "tsla.png", MSFT: "msft.png", GOOGL: "googl.png", AMZN: "amzn.svg",
  SP500: "sp500.png", NDX: "ndx.png",
};

// Stock PNGs are edge-to-edge marks; inset them so the round frame doesn't clip.
const PNG_INSET = 0.14;

export function TokenLogo({ symbol, size = 20, className }: { symbol: string; size?: number; className?: string }) {
  const base = symbol.replace(/^h(?=[A-Z])/, "");
  const logo = TOKEN_LOGOS[base];
  const frame = cn("inline-block shrink-0 rounded-full", className);
  if (!logo) {
    return (
      <span aria-hidden="true" className={cn(frame, "grid place-items-center bg-secondary text-[10px] font-medium text-muted-foreground")} style={{ width: size, height: size }}>
        {base.slice(0, 2)}
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element -- static export serves logos as-is
    <img src={`/tokens/${logo}`} alt="" width={size} height={size} className={cn(frame, "bg-white object-contain ring-1 ring-border")} style={{ width: size, height: size, padding: logo.endsWith(".png") ? size * PNG_INSET : 0 }} />
  );
}

const ICON_GRADIENTS = ["from-primary to-positive", "from-positive to-chart-3", "from-warning to-primary", "from-chart-2 to-chart-4"];

export function FundIcon({ seed, className }: { seed: number; className?: string }) {
  return <span aria-hidden="true" className={cn("block size-8 shrink-0 rounded-full bg-gradient-to-br", ICON_GRADIENTS[seed % ICON_GRADIENTS.length], className)} />;
}

export function Panel({ title, action, children, className, id }: { title: string; action?: ReactNode; children: ReactNode; className?: string; id?: string }) {
  return (
    <section aria-labelledby={id} className={cn("min-w-0 rounded-3xl border border-border bg-card p-6", className)}>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <h2 id={id} className="text-2xl font-normal tracking-tight">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

export function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center justify-between gap-4 border-t border-border py-2 text-sm">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="num min-w-0 text-right">{children}</dd>
    </div>
  );
}

export function Stat({ label, value, note }: { label: string; value: ReactNode; note?: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="num mt-1 truncate text-xl font-normal">{value}</dd>
      {note && <dd className="num mt-0.5 truncate text-xs text-muted-foreground">{note}</dd>}
    </div>
  );
}
