"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { AlertTriangle, ScrollText } from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";
import { committeeReveal, FULL } from "@/components/motion/timelines";
import { AssetMark, VERDICT_TONE } from "@/components/herd/signals";
import type { Legend, Verdict, VerdictRating } from "@/lib/api/types";
import { formatPrice, formatUsd } from "@/lib/format";
import { cn } from "@/lib/utils";

const SCALE: VerdictRating[] = ["Sell", "Underweight", "Hold", "Overweight", "Buy"];
const TONE_TEXT = { bull: "text-bull", bear: "text-bear", neutral: "text-foreground" };
const SIGNAL_RING = { bullish: "ring-bull text-bull", neutral: "ring-muted-foreground text-muted-foreground", bearish: "ring-bear text-bear" };
const pct = (n: number | null) => (n == null || !Number.isFinite(n) ? "n/a" : `${Math.round(n * 100)}%`);
// Committee and legend confidence arrive on a 0-100 scale; older runs stored 0-1.
const score = (n: number) => `${Math.round(n > 0 && n <= 1 ? n * 100 : n)}%`;

// Agents report signals and names loosely ("Bullish", "buy", "legend_warren_buffett").
function signalOf(raw: string): keyof typeof SIGNAL_RING {
  const s = raw.toLowerCase();
  if (s.startsWith("bull") || s === "buy") return "bullish";
  if (s.startsWith("bear") || s === "sell") return "bearish";
  return "neutral";
}
const legendName = (raw: string) => raw.replace(/^legend_/, "").replaceAll("_", " ").replace(/\b\w/g, (c) => c.toUpperCase());

function RatingRail({ verdict }: { verdict: VerdictRating }) {
  const index = SCALE.indexOf(verdict);
  return (
    <div data-reveal="meter" aria-hidden className="mt-3">
      <div className="relative grid grid-cols-5 gap-1">
        {SCALE.map((r, i) => (
          <div
            key={r}
            className={cn(
              "h-1.5 rounded-full",
              i < 2 ? "bg-bear/25" : i === 2 ? "bg-muted-foreground/25" : "bg-bull/25",
              i === index && (i < 2 ? "bg-bear" : i === 2 ? "bg-foreground" : "bg-bull"),
            )}
          />
        ))}
      </div>
      <div className="mt-1.5 grid grid-cols-5 text-[0.7rem] text-muted-foreground">
        {SCALE.map((r, i) => (
          <span key={r} className={cn("text-center first:text-left last:text-right", i === index && "text-foreground")}>
            {r}
          </span>
        ))}
      </div>
    </div>
  );
}

function LegendsStrip({ legends }: { legends: Legend[] }) {
  const [selected, setSelected] = useState<string | null>(null);
  const active = legends.find((l) => l.legend === selected);
  if (!legends.length) return null;
  return (
    <div className="mt-5">
      <p className="mb-2 text-sm text-muted-foreground">Investor legends, each a prompted persona. Pick one to read its take.</p>
      <div role="group" aria-label="Legends" className="flex flex-wrap gap-2">
        {legends.map((l) => {
          const name = legendName(l.legend);
          const signal = signalOf(l.signal);
          return (
            <button
              key={l.legend}
              type="button"
              data-reveal="legend"
              aria-pressed={selected === l.legend}
              aria-label={`${name}: ${signal}, ${score(l.confidence)} confident`}
              onClick={() => setSelected((s) => (s === l.legend ? null : l.legend))}
              className={cn(
                "flex max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-full border bg-raised py-1 pr-3 pl-1 text-sm transition-colors hover:border-foreground/40",
                selected === l.legend && "border-brass",
              )}
            >
              <span className={cn("grid size-6 shrink-0 place-items-center rounded-full bg-card font-heading text-xs ring-1", SIGNAL_RING[signal])}>
                {name[0]}
              </span>
              <span className="truncate">{name}</span>
              <span className="num text-xs text-muted-foreground">{score(l.confidence)}</span>
            </button>
          );
        })}
      </div>
      {active && (
        <blockquote aria-live="polite" className="mt-3 text-sm break-words">
          <span className="capitalize">{signalOf(active.signal)}.</span> {active.reasoning || "No reasoning recorded."}
          <footer className="mt-1 text-xs text-muted-foreground">{legendName(active.legend)}, as prompted persona</footer>
        </blockquote>
      )}
    </div>
  );
}

export function VerdictCard({ verdict, debateLink = true }: { verdict: Verdict; debateLink?: boolean }) {
  const root = useRef<HTMLElement>(null);
  const tone = VERDICT_TONE[verdict.verdict];
  const label = verdict.manual ? "Manager order" : "Committee verdict";
  const stats: [string, string, string?][] = [
    ...(verdict.manual
      ? [["Size", verdict.size_usd ? formatUsd(verdict.size_usd) : "n/a"] as [string, string]]
      : [["Confidence", score(verdict.confidence)] as [string, string], ["Kronos p(up)", pct(verdict.p_up)] as [string, string]]),
    ...(Number(verdict.stop) > 0 ? [["Stop", formatPrice(verdict.stop), "text-bear"] as [string, string, string]] : []),
    ...(Number(verdict.target) > 0 ? [["Target", formatPrice(verdict.target), "text-bull"] as [string, string, string]] : []),
  ];
  const cases = (
    [
      ["Bull", verdict.bull_summary],
      ["Bear", verdict.bear_summary],
    ] as const
  ).filter(([, text]) => text?.trim());

  useGSAP(
    () => {
      const mm = gsap.matchMedia();
      mm.add(FULL, () => {
        if (root.current) committeeReveal(root.current);
      });
      return () => mm.revert();
    },
    { scope: root },
  );

  return (
    <article
      ref={root}
      aria-label={`${label} on ${verdict.asset}: ${verdict.verdict}`}
      className="@container relative overflow-hidden rounded-xl border bg-card"
    >
      <div className="p-4 @md:p-6">
        <div className="flex flex-col gap-4 @lg:flex-row @lg:items-start @lg:justify-between">
          <div data-reveal="rating" className="min-w-0">
            <p className="flex items-center gap-2 text-sm text-muted-foreground">
              <AssetMark symbol={verdict.asset} size="xs" /> {label} on {verdict.asset}
            </p>
            <p className={cn("mt-1 font-heading text-4xl font-light tracking-tight break-words @md:text-5xl", TONE_TEXT[tone])}>{verdict.verdict}</p>
          </div>
          <dl className="grid grid-cols-2 overflow-hidden rounded-lg border text-sm @lg:w-72" data-reveal="rating">
            {stats.map(([label, value, className]) => (
              <div key={label} className="border-b px-3 py-2 odd:border-r [&:nth-last-child(-n+2)]:border-b-0">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className={cn("num mt-0.5 text-base", className)}>{value}</dd>
              </div>
            ))}
          </dl>
        </div>
        {verdict.note && (
          <p role="note" className="mt-4 flex items-start gap-2 rounded-lg border border-bear/40 bg-bear/5 px-3 py-2 text-sm">
            <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-bear" />
            {verdict.note}
          </p>
        )}
        <RatingRail verdict={verdict.verdict} />
        <LegendsStrip legends={verdict.legends} />
        {cases.length > 0 && (
          <div className={cn("mt-5 grid gap-3", cases.length === 2 && "@md:grid-cols-2")}>
            {cases.map(([side, text]) => (
              <section
                key={side}
                data-reveal="case"
                className="rounded-lg bg-background/40 px-3.5 py-2.5"
              >
                <h3 className={cn("text-sm font-normal", side === "Bull" ? "text-bull" : "text-bear")}>{side} case</h3>
                <p className="mt-1 text-sm break-words">{text}</p>
              </section>
            ))}
          </div>
        )}
      </div>
      <footer data-reveal="footer" className="flex flex-wrap items-center justify-between gap-3 border-t px-4 py-3 @md:px-6">
        <span className="num text-xs text-muted-foreground">Decision #{verdict.decision_id}</span>
        {debateLink && (
          <Link href={`/decisions/${verdict.decision_id}`} className="inline-flex items-center gap-1.5 text-sm text-brass hover:underline">
            <ScrollText aria-hidden className="size-4" /> {verdict.manual ? "View the order" : "Read the full debate"}
          </Link>
        )}
      </footer>
    </article>
  );
}
