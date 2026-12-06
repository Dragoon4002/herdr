"use client";

import { ArrowLeftRight, CheckCircle2, Landmark, Loader2, Scale } from "lucide-react";
import Link from "next/link";
import { Area, AreaChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { CopyButton } from "@/components/herd/copy-button";
import { Card, Detail } from "@/components/herd/panel";
import { ErrorBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { AssetMark, HASHSCAN, HashScanLink } from "@/components/herd/signals";
import { Flash } from "@/components/markets/live-price";
import { Allocation } from "@/components/portfolio/portfolio-view";
import { Button } from "@/components/ui/button";
import { useEventLog, useHTokens, useSettleFund } from "@/lib/api/queries";
import type { Fund, HerdrEvent } from "@/lib/api/types";
import { describeEvent } from "@/lib/events";
import { bareSymbol, formatUsd, shortId, timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";

export const FUND_EVENTS = ["fund.trade", "fund.settled", "fund.created"];
const EVENT_ICON: Record<string, typeof Scale> = { "fund.trade": ArrowLeftRight, "fund.settled": Scale, "fund.created": Landmark };
const qty = new Intl.NumberFormat("en-US", { maximumFractionDigits: 6 });
const shortDate = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export const sharePrice = (v: string | number) => `$${Number(v).toFixed(4)}`;

// Timestamps may arrive as unix seconds (contract/HCS) or RFC 3339 (event log).
export function toIso(ts: string | number): string {
  const n = Number(ts);
  if (!Number.isFinite(n)) return String(ts);
  return new Date(n < 1e12 ? n * 1000 : n).toISOString();
}

export const scanUrl = (fund: Pick<Fund, "hashscan">, kind: "transaction" | "contract" | "topic" | "account", id: string) =>
  `${fund.hashscan || HASHSCAN}/${kind}/${id}`;

const heldRows = (fund: Fund) => fund.holdings.filter((h) => Number(h.valueUsd) > 0).toSorted((a, b) => Number(b.valueUsd) - Number(a.valueUsd));

const forFund = (vault: string) => (e: HerdrEvent) =>
  FUND_EVENTS.includes(e.type) && (!e.payload.fund || String(e.payload.fund).toLowerCase() === vault.toLowerCase());

// Shares launch at $1, each settlement records a price, and the live price closes the line.
export function sharePriceSeries(events: HerdrEvent[], fund: Fund, now = Date.now()) {
  const points = events
    .filter(forFund(fund.vault))
    .filter((e) => e.type === "fund.created" || (e.type === "fund.settled" && e.payload.share != null))
    .map((e) => ({ t: Date.parse(e.ts), price: e.type === "fund.created" ? 1 : Number(e.payload.share) }))
    .toSorted((a, b) => a.t - b.t);
  return [...points, { t: now, price: Number(fund.sharePriceUsd) }];
}

function ChartTooltip({ active, payload }: { active?: boolean; payload?: { payload: { t: number; price: number } }[] }) {
  const p = active && payload?.[0]?.payload;
  if (!p) return null;
  return (
    <div className="rounded-lg border bg-popover px-2.5 py-1.5 text-xs">
      <div className="num">{sharePrice(p.price)}</div>
      <div className="text-muted-foreground">{shortDate.format(p.t)}</div>
    </div>
  );
}

export function SharePriceChart({ fund }: { fund: Fund }) {
  const events = useEventLog();
  const points = events.data ? sharePriceSeries(events.data, fund) : [];
  const change = points.length > 1 ? points.at(-1)!.price / points[0].price - 1 : 0;
  return (
    <section aria-label="Share price history" className="rounded-3xl border bg-card p-5 sm:p-6">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div>
          <p className="text-sm text-muted-foreground">Share price</p>
          <p className="num mt-1 text-3xl font-light tracking-tight sm:text-4xl">{sharePrice(fund.sharePriceUsd)}</p>
        </div>
        {points.length > 1 && (
          <p className={cn("num text-sm", change >= 0 ? "text-bull" : "text-bear")}>
            {change >= 0 ? "+" : ""}
            {(change * 100).toFixed(2)}% since launch
          </p>
        )}
      </div>
      <div className="mt-4 h-56 sm:h-64">
        {points.length > 1 ? (
          <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 1, height: 1 }}>
            <AreaChart data={points} margin={{ top: 4, right: 0, bottom: 0, left: 0 }}>
              <defs>
                <linearGradient id="share-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="var(--brass)" stopOpacity={0.22} />
                  <stop offset="100%" stopColor="var(--brass)" stopOpacity={0} />
                </linearGradient>
              </defs>
              <XAxis dataKey="t" type="number" scale="time" domain={["dataMin", "dataMax"]} hide />
              <YAxis dataKey="price" domain={["auto", "auto"]} orientation="right" width={56} tickLine={false} axisLine={false} tick={{ fill: "var(--muted-foreground)", fontSize: 11 }} tickFormatter={(v: number) => `$${v.toFixed(3)}`} />
              <Tooltip content={<ChartTooltip />} cursor={{ stroke: "var(--border)" }} />
              <Area type="linear" dataKey="price" stroke="var(--brass)" strokeWidth={1.5} fill="url(#share-fill)" isAnimationActive={false} />
            </AreaChart>
          </ResponsiveContainer>
        ) : (
          <p className="grid h-full place-items-center text-sm text-muted-foreground">The price history starts at the first settlement.</p>
        )}
      </div>
    </section>
  );
}

export function Holdings({ fund }: { fund: Fund }) {
  const tokens = useHTokens();
  const kindOf = (symbol: string) => tokens.data?.find((t) => t.symbol === symbol)?.kind;
  const rows = heldRows(fund);
  const total = rows.reduce((s, h) => s + Number(h.valueUsd), 0);
  return (
    <Card title="Holdings">
      <div className="-mx-1 overflow-x-auto">
        <table className="w-full min-w-[480px] text-sm">
          <thead className="text-left text-xs text-muted-foreground">
            <tr className="border-b">
              <th scope="col" className="py-3 pl-3">Asset</th>
              <th scope="col" className="px-3 py-3 text-right">Balance</th>
              <th scope="col" className="px-3 py-3 text-right">Value ($)</th>
              <th scope="col" className="py-3 pr-3 text-right">Weight</th>
            </tr>
          </thead>
          <tbody className="num divide-y">
            {rows.length === 0 ? (
              <tr>
                <td colSpan={4} className="py-10 text-center">
                  <p className="text-foreground">The vault is empty</p>
                  <p className="mt-1 text-muted-foreground">Deposits become hUSDC holdings at the next settlement. The AI starts trading once there is cash.</p>
                </td>
              </tr>
            ) : (
              rows.map((h) => {
                const weight = (Number(h.valueUsd) / total) * 100;
                return (
                  <tr key={h.symbol} className="transition-colors hover:bg-secondary/30">
                    <td className="py-3 pl-3">
                      <span className="flex items-center gap-3">
                        <AssetMark symbol={bareSymbol(h.symbol)} kind={kindOf(h.symbol) ?? (h.symbol === "hUSDC" ? "stable" : undefined)} />
                        <span className="">{h.symbol}</span>
                      </span>
                    </td>
                    <td className="px-3 py-3 text-right">{qty.format(Number(h.balance))}</td>
                    <td className="px-3 py-3 text-right">
                      <Flash value={Number(h.valueUsd)}>{formatUsd(h.valueUsd)}</Flash>
                    </td>
                    <td className="py-3 pr-3">
                      <span className="flex items-center justify-end gap-2.5">
                        <span aria-hidden className="h-1 w-14 overflow-hidden rounded-full bg-secondary">
                          <span className="block h-full rounded-full bg-brass/80" style={{ width: `${weight}%` }} />
                        </span>
                        <span className="w-12 text-right text-muted-foreground">{weight.toFixed(1)}%</span>
                      </span>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

export function AllocationPanel({ fund }: { fund: Fund }) {
  const rows = heldRows(fund);
  if (!rows.length) return null;
  return (
    <Card title="Allocation">
      <Allocation data={rows.map((h) => ({ asset: h.symbol, value: Number(h.valueUsd) }))} />
    </Card>
  );
}

export function SidePanel({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rounded-[28px] border bg-secondary/60 p-5">
      <h2 className="text-lg font-normal tracking-tight">{title}</h2>
      {children}
    </section>
  );
}

export function PendingFlows({ fund }: { fund: Fund }) {
  const settle = useSettleFund();
  const { depositUsdc, redeemShares, investors } = fund.pending;
  const nothingPending = !Number(depositUsdc) && !Number(redeemShares);
  return (
    <SidePanel title="Pending deposits and redemptions">
      <dl className="mt-3">
        <Detail label="Deposits">
          <span className="num">{formatUsd(depositUsdc)}</span>
        </Detail>
        <Detail label="Redemptions">
          <span className="num">{qty.format(Number(redeemShares))} shares</span>
        </Detail>
        <Detail label="Investors">
          <span className="num">{investors}</span>
        </Detail>
      </dl>
      <p className="mt-2 text-xs leading-5 text-muted-foreground">
        Settlement mints shares for deposits and pays redemptions in hUSDC at the current NAV. Anyone can trigger it.
      </p>
      <Button className="mt-4 h-11 w-full" onClick={() => settle.mutate()} disabled={settle.isPending || nothingPending}>
        {settle.isPending ? <Loader2 aria-hidden className="animate-spin" /> : <Scale aria-hidden />}
        {settle.isPending ? "Settling…" : "Settle now"}
      </Button>
      {nothingPending && !settle.isSuccess && <p className="mt-2 text-center text-xs text-muted-foreground">Nothing is waiting.</p>}
      <div aria-live="polite" className="mt-3 empty:hidden">
        {settle.isSuccess && (
          <p className="flex flex-wrap items-center gap-2 text-sm text-bull">
            <CheckCircle2 aria-hidden className="size-4" /> Settled.
            <HashScanLink href={scanUrl(fund, "transaction", settle.data.tx)} label="View transaction" />
          </p>
        )}
        {settle.isError && <ErrorBlock label="settlement" error={settle.error} />}
      </div>
      {fund.lastSettle && (
        <p className="mt-4 flex flex-wrap items-center gap-x-2 border-t pt-3 text-xs text-muted-foreground">
          Last settled <time dateTime={toIso(fund.lastSettle.ts)}>{timeAgo(toIso(fund.lastSettle.ts))}</time>
          <HashScanLink href={scanUrl(fund, "transaction", fund.lastSettle.tx)} label="Transaction" />
        </p>
      )}
    </SidePanel>
  );
}

const truncateUaid = (uaid: string) => (uaid.length > 34 ? `${uaid.slice(0, 22)}…${uaid.slice(-8)}` : uaid);

export function IdentityCard({ fund }: { fund: Fund }) {
  return (
    <SidePanel title="AI identity">
      <dl className="mt-3 text-sm">
        <div className="pb-3">
          <dt className="text-xs text-muted-foreground">Universal agent ID (HCS-14)</dt>
          <dd className="mt-1.5 flex items-center gap-2">
            <code title={fund.uaid} className="num min-w-0 flex-1 truncate rounded-lg bg-background/60 px-2.5 py-1.5 text-xs">
              {truncateUaid(fund.uaid)}
            </code>
            <CopyButton value={fund.uaid} label="Copy agent ID" />
          </dd>
        </div>
        <Detail label="Decision log">
          <HashScanLink href={scanUrl(fund, "topic", fund.decisionsTopic)} label={`Topic ${fund.decisionsTopic}`} />
        </Detail>
        <Detail label="Executor">
          <HashScanLink href={scanUrl(fund, "account", fund.executor)} label={shortId(fund.executor)} />
        </Detail>
      </dl>
      <p className="mt-2 text-xs leading-5 text-muted-foreground">The executor can trade inside the vault. No key can move assets out of it.</p>
    </SidePanel>
  );
}

function ActivityRow({ event, fund }: { event: HerdrEvent; fund: Fund }) {
  const Icon = EVENT_ICON[event.type] ?? Scale;
  const tx = typeof event.payload.tx === "string" ? event.payload.tx : null;
  const decisionId = event.payload.decision_id;
  return (
    <li className="relative flex gap-3 pb-5 last:pb-0">
      <span aria-hidden className="absolute top-8 bottom-0 left-[15px] w-px bg-border in-[li:last-child]:hidden" />
      <span
        aria-hidden
        className={cn(
          "grid size-8 shrink-0 place-items-center rounded-full border bg-secondary/60",
          event.type === "fund.trade" ? "text-brass" : event.type === "fund.settled" ? "text-bull" : "text-sky",
        )}
      >
        <Icon className="size-3.5" />
      </span>
      <div className="min-w-0 pt-1">
        <p className="text-sm break-words">{describeEvent(event).title}</p>
        <p className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <time dateTime={event.ts}>{timeAgo(event.ts)}</time>
          {decisionId != null && (
            <Link href={`/decisions/${String(decisionId)}`} className="text-brass hover:underline">
              Decision #{String(decisionId)}
            </Link>
          )}
          {tx && <HashScanLink href={scanUrl(fund, "transaction", tx)} label="Transaction" />}
        </p>
      </div>
    </li>
  );
}

export function FundActivity({ fund }: { fund: Fund }) {
  const events = useEventLog();
  return (
    <Card title="Activity">
      <QueryState
        query={events}
        label="fund activity"
        skeleton={<SkeletonRows rows={4} />}
        isEmpty={(list) => !list.some(forFund(fund.vault))}
        empty={<p className="text-sm text-muted-foreground">No trades or settlements yet. They appear here as the AI acts.</p>}
      >
        {(list) => (
          <ol className="max-h-[440px] overflow-y-auto pr-1">
            {list
              .filter(forFund(fund.vault))
              .slice(0, 20)
              .map((e) => (
                <ActivityRow key={e.id} event={e} fund={fund} />
              ))}
          </ol>
        )}
      </QueryState>
    </Card>
  );
}
