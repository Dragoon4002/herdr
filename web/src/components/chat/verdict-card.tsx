"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { ScrollText } from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";
import { committeeReveal, FULL } from "@/components/motion/timelines";
import { VERDICT_TONE } from "@/components/herd/signals";
import type { Legend, Verdict, VerdictRating } from "@/lib/api/types";
import { formatPrice } from "@/lib/format";
import { cn } from "@/lib/utils";

const SCALE: VerdictRating[] = ["Sell", "Underweight", "Hold", "Overweight", "Buy"];
const TONE_TEXT = { bull: "text-bull", bear: "text-bear", neutral: "text-foreground" };
const SIGNAL_RING = { bullish: "ring-bull text-bull", neutral: "ring-muted-foreground text-muted-foreground", bearish: "ring-bear text-bear" };
const pct = (n: number | null) => (n == null || !Number.isFinite(n) ? "n/a" : `${Math.round(n * 100)}%`);
// Committee and legend confidence arrive on a 0-100 scale.
const score = (n: number) => `${Math.round(n)}%`;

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
          <span key={r} className={cn("text-center first:text-left last:text-right", i === index && "font-semibold text-foreground")}>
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
      <p className="mb-2 text-sm text-muted-foreground">Legends panel</p>
      <div role="group" aria-label="Legends" className="flex flex-wrap gap-2">
        {legends.map((l) => (
          <button
            key={l.legend}
            type="button"
            data-reveal="legend"
            aria-pressed={selected === l.legend}
            aria-label={`${l.legend}: ${l.signal}, ${score(l.confidence)} confident`}
            onClick={() => setSelected((s) => (s === l.legend ? null : l.legend))}
            className={cn(
              "flex items-center gap-2 rounded-full border bg-raised py-1 pr-3 pl-1 text-sm transition-colors hover:border-foreground/40",
              selected === l.legend && "border-brass",
            )}
          >
            <span className={cn("grid size-7 place-items-center rounded-full bg-card font-heading text-xs font-bold ring-2", SIGNAL_RING[l.signal])}>
              {l.legend[0]}
            </span>
            <span>{l.legend}</span>
            <span className="num text-xs text-muted-foreground">{score(l.confidence)}</span>
          </button>
        ))}
      </div>
      {active && (
        <blockquote aria-live="polite" className="mt-3 border-l-2 border-brass pl-3 text-sm">
          <span className="font-semibold capitalize">{active.signal}.</span> {active.reasoning}
          <footer className="mt-1 text-xs text-muted-foreground">{active.legend}, as prompted persona</footer>
        </blockquote>
      )}
    </div>
  );
}

export function VerdictCard({ verdict, debateLink = true }: { verdict: Verdict; debateLink?: boolean }) {
  const root = useRef<HTMLElement>(null);
  const tone = VERDICT_TONE[verdict.verdict];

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
      aria-label={`Committee verdict on ${verdict.asset}: ${verdict.verdict}`}
      className="relative overflow-hidden rounded-2xl border bg-card"
    >
      <div aria-hidden className={cn("absolute inset-x-0 top-0 h-0.5", tone === "bull" ? "bg-bull" : tone === "bear" ? "bg-bear" : "bg-brass")} />
      <div className="p-5 sm:p-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div data-reveal="rating">
            <p className="text-sm text-muted-foreground">Committee verdict on {verdict.asset}</p>
            <p className={cn("font-heading text-4xl font-bold tracking-tight sm:text-5xl", TONE_TEXT[tone])}>{verdict.verdict}</p>
          </div>
          <dl className="grid grid-cols-2 gap-x-6 gap-y-1 text-sm" data-reveal="rating">
            <dt className="text-muted-foreground">Confidence</dt>
            <dd className="num text-right font-semibold">{score(verdict.confidence)}</dd>
            <dt className="text-muted-foreground">Kronos p(up)</dt>
            <dd className="num text-right font-semibold">{pct(verdict.p_up)}</dd>
            <dt className="text-muted-foreground">Stop</dt>
            <dd className="num text-right font-semibold text-bear">{formatPrice(verdict.stop)}</dd>
            <dt className="text-muted-foreground">Target</dt>
            <dd className="num text-right font-semibold text-bull">{formatPrice(verdict.target)}</dd>
          </dl>
        </div>
        <RatingRail verdict={verdict.verdict} />
        <LegendsStrip legends={verdict.legends} />
        <div className="mt-5 grid gap-3 sm:grid-cols-2">
          <section data-reveal="case" className="rounded-xl border border-bull/25 bg-bull/5 p-3.5">
            <h3 className="text-sm font-semibold text-bull">Bull case</h3>
            <p className="mt-1 text-sm">{verdict.bull_summary}</p>
          </section>
          <section data-reveal="case" className="rounded-xl border border-bear/25 bg-bear/5 p-3.5">
            <h3 className="text-sm font-semibold text-bear">Bear case</h3>
            <p className="mt-1 text-sm">{verdict.bear_summary}</p>
          </section>
        </div>
      </div>
      <footer data-reveal="footer" className="flex items-center justify-between gap-3 border-t px-5 py-3 sm:px-6">
        <span className="num text-xs text-muted-foreground">Decision #{verdict.decision_id}</span>
        {debateLink && (
          <Link href={`/decisions/${verdict.decision_id}`} className="inline-flex items-center gap-1.5 text-sm font-medium text-brass hover:underline">
            <ScrollText aria-hidden className="size-4" /> Read the full debate
          </Link>
        )}
      </footer>
    </article>
  );
}
