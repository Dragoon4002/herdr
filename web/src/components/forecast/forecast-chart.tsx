"use client";

import dynamic from "next/dynamic";
import { Skeleton } from "@/components/ui/skeleton";
import { useDecision, useHistory } from "@/lib/api/queries";
import type { Forecast } from "@/lib/api/types";
import { formatPrice } from "@/lib/format";
import { cn } from "@/lib/utils";

const PriceChart = dynamic(() => import("@/components/markets/price-chart"), { ssr: false, loading: () => <Skeleton className="h-[380px] w-full bg-raised" /> });

const REGIME: Record<Forecast["regime"], string> = { up: "Trending up", down: "Trending down", choppy: "Choppy" };

function Stat({ label, value, className }: { label: string; value: string; className?: string }) {
  return (
    <div>
      <p className="text-xs text-muted-foreground">{label}</p>
      <p className={cn("num mt-0.5 text-sm", className)}>{value}</p>
    </div>
  );
}

// Kronos cone over the recent hourly candles; the same chart Markets shows, sized for a chat answer or a verdict.
export function ForecastChart({ asset, forecast }: { asset: string; forecast: Forecast }) {
  const history = useHistory(asset);
  const pUp = Math.round(forecast.p_up * 100);
  return (
    <figure className="space-y-4 rounded-2xl border bg-card/60 p-4">
      <figcaption className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <div>
          <p className="text-sm text-muted-foreground">Kronos forecast · {asset} · next 24h</p>
          <p className={cn("mt-1 text-2xl font-light", pUp >= 50 ? "text-bull" : "text-bear")}>{pUp}% chance up</p>
        </div>
        <div className="flex gap-6">
          <Stat label="Low (p5)" value={`$${formatPrice(forecast.end_p5)}`} />
          <Stat label="Median" value={`$${formatPrice(forecast.end_p50)}`} />
          <Stat label="High (p95)" value={`$${formatPrice(forecast.end_p95)}`} />
          <Stat label="Regime" value={REGIME[forecast.regime] ?? forecast.regime} />
        </div>
      </figcaption>
      {history.data?.candles.length ? (
        <PriceChart candles={history.data.candles} forecast={forecast} label={`${asset} hourly price with Kronos forecast band`} />
      ) : history.isPending ? (
        <Skeleton className="h-[380px] w-full bg-raised" />
      ) : (
        <p className="text-sm text-muted-foreground">No price history to draw for {asset}.</p>
      )}
    </figure>
  );
}

export function DecisionForecast({ decisionId }: { decisionId: number }) {
  const decision = useDecision(String(decisionId));
  const d = decision.data;
  return d?.forecast ? <ForecastChart asset={d.verdict.asset} forecast={d.forecast} /> : null;
}
