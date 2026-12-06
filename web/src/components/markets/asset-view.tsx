"use client";

import { ArrowLeft, Clock, Newspaper } from "lucide-react";
import dynamic from "next/dynamic";
import Link from "next/link";
import { LiveCommittee } from "@/components/committee/live-committee";
import { Panel } from "@/components/herd/panel";
import { SMALL_TRADE_HINT } from "@/components/trade/risk-checks";
import {
  EmptyBlock,
  ErrorBlock,
  QueryState,
} from "@/components/herd/query-state";
import { AssetMark, SafeLink, VerdictPill } from "@/components/herd/signals";
import { Skeleton } from "@/components/ui/skeleton";
import { useTicks } from "@/hooks/use-ticks";
import { ApiError } from "@/lib/api/client";
import {
  useDecisions,
  useForecast,
  useFunding,
  useHistory,
  useNews,
  usePrice,
  useTokens,
} from "@/lib/api/queries";
import type { Forecast } from "@/lib/api/types";
import { formatPct, formatPrice, timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";
import { LivePrice } from "./live-price";
import { MARKET_CLOSED_TEXT } from "./stocks-notice";

const PriceChart = dynamic(() => import("./price-chart"), {
  ssr: false,
  loading: () => <Skeleton className="h-[380px] w-full bg-raised" />,
});

const REGIME_TEXT = {
  up: "Trending up",
  down: "Trending down",
  choppy: "Choppy",
};
const FUNDING_PERIODS_PER_YEAR = 3 * 365;

function ForecastPanel({
  forecast,
  error,
  isPending,
}: {
  forecast?: Forecast;
  error: unknown;
  isPending: boolean;
}) {
  if (isPending) return <Skeleton className="h-40 w-full bg-raised" />;
  if (error) {
    const off =
      error instanceof ApiError &&
      (error.code === "forecast_unavailable" || error.status === 503);
    return off ? (
      <EmptyBlock title="Forecast unavailable">
        The model is off or still loading. Trades fall back to a 2× ATR stop and
        the forecast filter is skipped.
      </EmptyBlock>
    ) : (
      <ErrorBlock label="the forecast" error={error} />
    );
  }
  if (!forecast) return null;
  const pUp = Math.round(forecast.p_up * 100);
  return (
    <div>
      <div className="flex items-end justify-between gap-3">
        <div>
          <p className="text-sm text-muted-foreground">
            Chance of a higher close in 24h
          </p>
          <p
            className={cn(
              "num font-heading text-4xl font-normal",
              pUp >= 50 ? "text-bull" : "text-bear",
            )}
          >
            {pUp}%
          </p>
        </div>
        <p className="text-right text-sm text-muted-foreground">
          {REGIME_TEXT[forecast.regime]}
        </p>
      </div>
      <div
        aria-hidden
        className="mt-3 h-2 overflow-hidden rounded-full bg-bear/30"
      >
        <div
          className="h-full rounded-full bg-bull"
          style={{ width: `${pUp}%` }}
        />
      </div>
      <dl className="mt-4 grid grid-cols-3 gap-2 text-sm">
        {[
          ["Low (p5)", forecast.end_p5],
          ["Median", forecast.end_p50],
          ["High (p95)", forecast.end_p95],
        ].map(([k, v]) => (
          <div key={k} className="rounded-lg bg-raised p-2">
            <dt className="text-xs text-muted-foreground">{k}</dt>
            <dd className="num">{formatPrice(v)}</dd>
          </div>
        ))}
      </dl>
      <p className="mt-3 text-xs text-muted-foreground">
        {forecast.model}
        {forecast.latency_ms > 0 &&
          `, ${(forecast.latency_ms / 1000).toFixed(1)} s`}
        . The dashed band on the chart is the 90% range.
      </p>
    </div>
  );
}

function Derivatives({ asset }: { asset: string }) {
  const funding = useFunding(asset);
  return (
    <Panel title="Perp funding and open interest">
      <QueryState
        query={funding}
        label="funding"
        isEmpty={(rows) => rows.length === 0}
        empty={
          <p className="text-sm text-muted-foreground">
            No perpetual markets for {asset}.
          </p>
        }
      >
        {(rows) => (
          <table className="w-full text-sm">
            <thead className="text-left text-xs text-muted-foreground">
              <tr>
                <th scope="col" className="pb-2">
                  Venue
                </th>
                <th scope="col" className="pb-2 text-right">
                  Funding, APR
                </th>
                <th scope="col" className="pb-2 text-right">
                  Open interest
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => {
                const apr = Number(r.rate) * FUNDING_PERIODS_PER_YEAR * 100;
                return (
                  <tr key={r.venue} className="border-t">
                    <td className="py-2 capitalize">{r.venue}</td>
                    <td
                      className={cn(
                        "num py-2 text-right",
                        apr >= 0 ? "text-bull" : "text-bear",
                      )}
                    >
                      {formatPct(apr, 1)}
                    </td>
                    <td className="num py-2 text-right">
                      ${(Number(r.oi) / 1e6).toFixed(1)}M
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </QueryState>
    </Panel>
  );
}

function MarketHours({ ticker }: { ticker: string }) {
  const price = usePrice(ticker);
  return (
    <Panel title="Stock">
      <QueryState query={price} label="market hours">
        {(p) => (
          <div className="space-y-2 text-sm">
            <p
              className={cn(
                "flex items-center gap-2",
                p.market_open ? "text-bull" : "text-brass",
              )}
            >
              <Clock aria-hidden className="size-4" />
              {p.market_open
                ? "US stock market open: tokenized stocks are trading"
                : MARKET_CLOSED_TEXT}
            </p>
            <p className="text-muted-foreground">
              The risk gate blocks {ticker} trades while the market is closed,
              in paper and live.
            </p>
            <p className="text-muted-foreground">{SMALL_TRADE_HINT}</p>
          </div>
        )}
      </QueryState>
    </Panel>
  );
}

function News({ asset }: { asset: string }) {
  const news = useNews(asset);
  return (
    <Panel title="News">
      <QueryState
        query={news}
        label="news"
        isEmpty={(n) => !n.length}
        empty={
          <p className="text-sm text-muted-foreground">
            No recent headlines for {asset}.
          </p>
        }
      >
        {(items) => (
          <ul className="space-y-3">
            {items.map((n) => (
              <li key={n.id} className="flex gap-3">
                <Newspaper
                  aria-hidden
                  className="mt-0.5 size-4 shrink-0 text-muted-foreground"
                />
                <div className="min-w-0">
                  <SafeLink
                    href={n.url}
                    className="text-sm break-words hover:text-brass"
                  >
                    {n.title}
                  </SafeLink>
                  <p className="text-xs text-muted-foreground">
                    {n.source}, <time dateTime={n.ts}>{timeAgo(n.ts)}</time>
                  </p>
                </div>
              </li>
            ))}
          </ul>
        )}
      </QueryState>
    </Panel>
  );
}

function PastCalls({ asset }: { asset: string }) {
  const decisions = useDecisions(asset);
  return (
    <Panel title="Herdr’s calls">
      <QueryState
        query={decisions}
        label="past calls"
        isEmpty={(d) => !d.length}
        empty={
          <p className="text-sm text-muted-foreground">
            The committee hasn’t looked at {asset} yet.
          </p>
        }
      >
        {(list) => (
          <ul className="space-y-1">
            {list.slice(0, 6).map((d) => (
              <li key={d.id}>
                <Link
                  href={`/decisions/${d.id}`}
                  className="flex items-center justify-between gap-3 rounded-lg px-2 py-1.5 text-sm hover:bg-raised"
                >
                  <VerdictPill verdict={d.verdict} />
                  <span className="text-muted-foreground">
                    {timeAgo(d.created_at)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </QueryState>
    </Panel>
  );
}

export function AssetView({ asset }: { asset: string }) {
  const tokens = useTokens();
  const token = tokens.data?.find((t) => t.symbol === asset);
  const history = useHistory(asset);
  const forecast = useForecast(history.data);
  const price = usePrice(asset);
  const ticks = useTicks([asset]);
  const isStock = token?.kind === "stock";

  return (
    <div className="space-y-6">
      <Link
        href="/markets"
        className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft aria-hidden className="size-4" /> Markets
      </Link>
      <header className="flex flex-wrap items-center gap-4">
        <AssetMark symbol={asset} kind={token?.kind} size="lg" />
        <div className="min-w-0">
          <h1 className="text-3xl font-normal">{asset}</h1>
          <p className="text-muted-foreground">
            {token ? `${token.name}, token ${token.token_id}` : "Hedera market"}
          </p>
        </div>
        <div className="ml-auto text-right">
          <p className="font-heading text-3xl font-normal">
            <LivePrice tick={ticks[asset]} fallback={price.data?.px} />
          </p>
          <p className="text-xs text-muted-foreground">
            {price.data?.stale ? (
              <span className="text-brass">
                Price is stale. The risk gate blocks trades until it refreshes.
              </span>
            ) : (
              `via ${price.data?.source ?? "…"}`
            )}
          </p>
        </div>
      </header>
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_380px]">
        <div className="min-w-0 space-y-6">
          <Panel
            title="Hourly candles with Kronos 24h forecast"
            bodyClassName="p-2 sm:p-3"
          >
            {history.isError ? (
              <ErrorBlock
                label="price history"
                error={history.error}
                onRetry={() => history.refetch()}
              />
            ) : history.data ? (
              <PriceChart
                candles={history.data.candles}
                forecast={forecast.data}
                livePx={ticks[asset]?.px}
                label={`${asset} hourly price chart with forecast band`}
              />
            ) : (
              <Skeleton className="h-[380px] w-full bg-raised" />
            )}
          </Panel>
          {/* Secondary panels sit under the chart so the left column grows alongside the committee column. */}
          <div className="grid gap-6 lg:grid-cols-2 2xl:grid-cols-3">
            {isStock ? (
              <MarketHours ticker={asset} />
            ) : (
              <Derivatives asset={asset} />
            )}
            <News asset={asset} />
            <PastCalls asset={asset} />
          </div>
        </div>
        <div className="space-y-6">
          <Panel title="Forecast">
            <ForecastPanel
              forecast={forecast.data}
              error={forecast.error}
              isPending={forecast.isPending && !forecast.isError}
            />
          </Panel>
          <LiveCommittee asset={asset} kind={isStock ? "stock" : "crypto"} />
        </div>
      </div>
    </div>
  );
}
