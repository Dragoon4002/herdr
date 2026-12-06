"use client";

import { ArrowLeftRight, CheckCircle2, Landmark, Loader2, Scale } from "lucide-react";
import Link from "next/link";
import { CopyButton } from "@/components/herd/copy-button";
import { Panel } from "@/components/herd/panel";
import { EmptyBlock, ErrorBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { AssetMark, HASHSCAN, HashScanLink } from "@/components/herd/signals";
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

// Timestamps may arrive as unix seconds (contract/HCS) or RFC 3339 (event log).
export function toIso(ts: string | number): string {
  const n = Number(ts);
  if (!Number.isFinite(n)) return String(ts);
  return new Date(n < 1e12 ? n * 1000 : n).toISOString();
}

export const scanUrl = (fund: Pick<Fund, "hashscan">, kind: "transaction" | "contract" | "topic" | "account", id: string) =>
  `${fund.hashscan || HASHSCAN}/${kind}/${id}`;

const heldRows = (fund: Fund) => fund.holdings.filter((h) => Number(h.valueUsd) > 0).toSorted((a, b) => Number(b.valueUsd) - Number(a.valueUsd));

export function Holdings({ fund }: { fund: Fund }) {
  const tokens = useHTokens();
  const kindOf = (symbol: string) => tokens.data?.find((t) => t.symbol === symbol)?.kind;
  const rows = heldRows(fund);
  const total = rows.reduce((s, h) => s + Number(h.valueUsd), 0);
  if (!rows.length) {
    return (
      <Panel title="Holdings">
        <EmptyBlock title="The vault is empty">Deposits become hUSDC holdings at the next settlement. The AI starts trading once there is cash.</EmptyBlock>
      </Panel>
    );
  }
  return (
    <Panel title="Holdings" bodyClassName="overflow-x-auto px-0 py-3">
        <table className="w-full min-w-[420px] text-sm">
          <thead className="text-left text-xs text-muted-foreground">
            <tr className="border-b">
              <th scope="col" className="px-4 pb-2.5 font-medium">Asset</th>
              <th scope="col" className="pb-2.5 text-right font-medium">Balance</th>
              <th scope="col" className="pb-2.5 text-right font-medium">Value</th>
              <th scope="col" className="w-28 px-4 pb-2.5 text-right font-medium">Weight</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((h) => {
              const weight = (Number(h.valueUsd) / total) * 100;
              return (
                <tr key={h.symbol} className="border-b last:border-0">
                  <td className="px-4 py-2.5">
                    <span className="flex items-center gap-2.5">
                      <AssetMark symbol={bareSymbol(h.symbol)} kind={kindOf(h.symbol) ?? (h.symbol === "hUSDC" ? "stable" : undefined)} />
                      <span className="font-medium">{h.symbol}</span>
                    </span>
                  </td>
                  <td className="num py-2.5 text-right">{qty.format(Number(h.balance))}</td>
                  <td className="num py-2.5 text-right font-medium">{formatUsd(h.valueUsd)}</td>
                  <td className="px-4 py-2.5">
                    <span className="flex items-center justify-end gap-2">
                      <span aria-hidden className="h-1.5 w-12 overflow-hidden rounded-full bg-raised">
                        <span className="block h-full rounded-full bg-brass" style={{ width: `${weight}%` }} />
                      </span>
                      <span className="num w-12 text-right text-muted-foreground">{weight.toFixed(1)}%</span>
                    </span>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
    </Panel>
  );
}

export function AllocationPanel({ fund }: { fund: Fund }) {
  const rows = heldRows(fund);
  if (!rows.length) return null;
  return (
    <Panel title="Allocation">
      <Allocation data={rows.map((h) => ({ asset: h.symbol, value: Number(h.valueUsd) }))} />
    </Panel>
  );
}

export function PendingFlows({ fund }: { fund: Fund }) {
  const settle = useSettleFund();
  const { depositUsdc, redeemShares, investors } = fund.pending;
  const nothingPending = !Number(depositUsdc) && !Number(redeemShares);
  return (
    <Panel title="Pending deposits and redemptions">
      <dl className="grid grid-cols-3 gap-2 text-sm">
        <div className="rounded-lg bg-raised p-2.5">
          <dt className="text-xs text-muted-foreground">Deposits</dt>
          <dd className="num font-semibold">{formatUsd(depositUsdc)}</dd>
        </div>
        <div className="rounded-lg bg-raised p-2.5">
          <dt className="text-xs text-muted-foreground">Redemptions</dt>
          <dd className="num font-semibold">{qty.format(Number(redeemShares))} sh</dd>
        </div>
        <div className="rounded-lg bg-raised p-2.5">
          <dt className="text-xs text-muted-foreground">Investors</dt>
          <dd className="num font-semibold">{investors}</dd>
        </div>
      </dl>
      <p className="mt-3 text-sm text-muted-foreground">
        Settlement mints shares for deposits and pays redemptions in hUSDC at the current NAV. Anyone can trigger it.
      </p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <Button onClick={() => settle.mutate()} disabled={settle.isPending || nothingPending}>
          {settle.isPending ? <Loader2 aria-hidden className="animate-spin" /> : <Scale aria-hidden />}
          {settle.isPending ? "Settling…" : "Settle now"}
        </Button>
        {nothingPending && !settle.isSuccess && <span className="text-sm text-muted-foreground">Nothing is waiting.</span>}
      </div>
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
    </Panel>
  );
}

const truncateUaid = (uaid: string) => (uaid.length > 34 ? `${uaid.slice(0, 22)}…${uaid.slice(-8)}` : uaid);

export function IdentityCard({ fund }: { fund: Fund }) {
  return (
    <Panel title="AI identity">
      <dl className="space-y-3.5 text-sm">
        <div>
          <dt className="text-xs text-muted-foreground">Universal agent ID (HCS-14)</dt>
          <dd className="mt-1 flex items-center gap-2">
            <code title={fund.uaid} className="num min-w-0 flex-1 truncate rounded-md bg-raised px-2 py-1.5 text-xs">
              {truncateUaid(fund.uaid)}
            </code>
            <CopyButton value={fund.uaid} label="Copy agent ID" />
          </dd>
        </div>
        <div className="flex items-center justify-between gap-3">
          <dt className="text-muted-foreground">Decision log</dt>
          <dd>
            <HashScanLink href={scanUrl(fund, "topic", fund.decisionsTopic)} label={`Topic ${fund.decisionsTopic}`} />
          </dd>
        </div>
        <div className="flex items-center justify-between gap-3">
          <dt className="text-muted-foreground">Executor</dt>
          <dd>
            <HashScanLink href={scanUrl(fund, "account", fund.executor)} label={shortId(fund.executor)} />
          </dd>
        </div>
      </dl>
      <p className="mt-4 text-xs text-muted-foreground">The executor can trade inside the vault. No key can move assets out of it.</p>
    </Panel>
  );
}

const forFund = (vault: string) => (e: HerdrEvent) =>
  FUND_EVENTS.includes(e.type) && (!e.payload.fund || String(e.payload.fund).toLowerCase() === vault.toLowerCase());

function ActivityRow({ event, fund }: { event: HerdrEvent; fund: Fund }) {
  const Icon = EVENT_ICON[event.type] ?? Scale;
  const tx = typeof event.payload.tx === "string" ? event.payload.tx : null;
  const decisionId = event.payload.decision_id;
  return (
    <li className="relative flex gap-3 pb-5 last:pb-0">
      <span aria-hidden className="absolute top-9 bottom-0 left-[17px] w-px bg-border in-[li:last-child]:hidden" />
      <span
        aria-hidden
        className={cn(
          "grid size-9 shrink-0 place-items-center rounded-full border bg-card",
          event.type === "fund.trade" ? "text-brass" : event.type === "fund.settled" ? "text-bull" : "text-sky",
        )}
      >
        <Icon className="size-4" />
      </span>
      <div className="min-w-0 pt-1.5">
        <p className="text-sm font-medium break-words">{describeEvent(event).title}</p>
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
    <Panel title="Recent fund activity">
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
    </Panel>
  );
}
