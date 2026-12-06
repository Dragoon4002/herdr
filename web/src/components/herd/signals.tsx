import { ArrowDownRight, ArrowUpRight, ExternalLink, Minus } from "lucide-react";
import type { Mode, VerdictRating } from "@/lib/api/types";
import { safeExternalUrl } from "@/lib/safe-url";
import { bareSymbol } from "@/lib/format";
import { cn } from "@/lib/utils";

export type Tone = "bull" | "bear" | "neutral";

const TONE_TEXT: Record<Tone, string> = {
  bull: "text-bull",
  bear: "text-bear",
  neutral: "text-muted-foreground",
};

const TONE_ICON = { bull: ArrowUpRight, bear: ArrowDownRight, neutral: Minus };

export const toneOf = (n: number): Tone => (n > 0 ? "bull" : n < 0 ? "bear" : "neutral");

export const VERDICT_TONE: Record<VerdictRating, Tone> = {
  Buy: "bull",
  Overweight: "bull",
  Hold: "neutral",
  Underweight: "bear",
  Sell: "bear",
  Skipped: "neutral",
  Running: "neutral",
  Failed: "bear",
};

export function Delta({ value, children, className }: { value: number; children: React.ReactNode; className?: string }) {
  const tone = toneOf(value);
  const Icon = TONE_ICON[tone];
  return (
    <span className={cn("num inline-flex items-center gap-0.5", TONE_TEXT[tone], className)}>
      <Icon aria-hidden className="size-3.5" />
      {children}
    </span>
  );
}

export function VerdictPill({ verdict, className }: { verdict: VerdictRating; className?: string }) {
  const tone = VERDICT_TONE[verdict];
  const Icon = TONE_ICON[tone];
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs",
        tone === "bull" && "border-bull/40 bg-bull/10 text-bull",
        tone === "bear" && "border-bear/40 bg-bear/10 text-bear",
        tone === "neutral" && "border-border bg-raised text-foreground",
        className,
      )}
    >
      <Icon aria-hidden className="size-3" />
      {verdict}
    </span>
  );
}

export function ModeBadge({ mode, className }: { mode: Mode | undefined; className?: string }) {
  const live = mode === "live";
  return (
    <span
      data-testid="mode-badge"
      className={cn(
        "inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-xs",
        live ? "bg-bear text-[#2a0a0e]" : "bg-warning/10 text-warning",
        className,
      )}
      title={live ? "Live: real orders on Hedera testnet" : "Paper: simulated fills on live prices"}
    >
      <span aria-hidden className={cn("size-1.5 rounded-full", live ? "animate-pulse bg-[#2a0a0e]" : "bg-warning")} />
      {mode ? (live ? "Live" : "Paper") : "…"}
      <span className="sr-only"> trading mode</span>
    </span>
  );
}

export function SafeLink({ href, children, className }: { href: string | null | undefined; children: React.ReactNode; className?: string }) {
  const safe = safeExternalUrl(href);
  if (!safe) return <span className={className}>{children}</span>;
  return (
    <a href={safe} target="_blank" rel="noreferrer noopener" className={className}>
      {children}
    </a>
  );
}

export const HASHSCAN = "https://hashscan.io/testnet";

export function HashScanLink({ href, label = "HashScan" }: { href: string; label?: string }) {
  return (
    <SafeLink href={href} className="inline-flex items-center gap-1 rounded-md text-sm text-sky underline-offset-4 hover:underline">
      {label}
      <ExternalLink aria-hidden className="size-3.5" />
      <span className="sr-only"> (opens in new tab)</span>
    </SafeLink>
  );
}

const KIND_RING: Record<string, string> = {
  stock: "ring-sky/60 text-sky",
  stable: "ring-muted-foreground text-muted-foreground",
  native: "ring-brass/70 text-brass",
  crypto: "ring-bull/50 text-bull",
  index: "ring-amber-400/60 text-amber-400",
};

const TOKEN_LOGOS: Record<string, string> = {
  USDC: "usdc.svg", HBAR: "hbar.svg", BTC: "btc.svg", ETH: "eth.svg", SOL: "sol.svg",
  NVDA: "nvda.png", AAPL: "aapl.png", TSLA: "tsla.png", MSFT: "msft.png", GOOGL: "googl.png", AMZN: "amzn.svg",
  SP500: "sp500.png", NDX: "ndx.png", SPY: "sp500.png", QQQ: "ndx.png",
};

// Stock PNGs are edge-to-edge marks; inset them so the round frame doesn't clip.
const PNG_INSET = 0.14;
const MARK_SIZE = { xs: 16, sm: 24, md: 32, lg: 44 } as const;

export function AssetMark({ symbol, kind = "crypto", size = "md" }: { symbol: string; kind?: string; size?: keyof typeof MARK_SIZE }) {
  const logo = TOKEN_LOGOS[bareSymbol(symbol)];
  const sizeClass = cn(size === "xs" && "size-4 text-[0.55rem]", size === "sm" && "size-6 text-[0.7rem]", size === "md" && "size-8 text-[0.58rem] tracking-tight", size === "lg" && "size-11 text-sm");
  if (logo) {
    return (
      // eslint-disable-next-line @next/next/no-img-element -- static export serves logos as-is
      <img
        src={`/tokens/${logo}`}
        alt=""
        width={MARK_SIZE[size]}
        height={MARK_SIZE[size]}
        className={cn("shrink-0 rounded-full bg-white object-contain ring-1 ring-border", sizeClass)}
        style={{ padding: logo.endsWith(".png") ? MARK_SIZE[size] * PNG_INSET : 0 }}
      />
    );
  }
  return (
    <span
      aria-hidden
      className={cn("inline-grid shrink-0 place-items-center rounded-full bg-raised font-heading ring-1", KIND_RING[kind] ?? KIND_RING.crypto, sizeClass)}
    >
      {size === "sm" || size === "xs" ? symbol[0] : symbol.slice(0, 4)}
    </span>
  );
}
