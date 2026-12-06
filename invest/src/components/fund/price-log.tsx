"use client";

import { deployments, hashscan } from "@/config/chain";
import { usePriceLog } from "@/hooks/queries";
import { formatUsd, timeAgo } from "@/lib/format";
import { ExternalLink, Panel, TokenLogo } from "@/components/fund-bits";
import { EmptyNote, ErrorNote } from "@/components/states";
import { Skeleton } from "@/components/ui/skeleton";

const STALE_AFTER_S = 1800;

export function PriceLog() {
  const { data: prices, isPending, error, refetch } = usePriceLog();
  const rows = Object.entries(prices ?? {}).sort(([a], [b]) => a.localeCompare(b));
  return (
    <Panel
      title="Oracle prices"
      id="prices"
      action={deployments.pricesTopic && <ExternalLink href={hashscan.topic(deployments.pricesTopic)} className="text-sm text-muted-foreground">Topic {deployments.pricesTopic}</ExternalLink>}
    >
      <p className="-mt-2 mb-4 text-sm text-muted-foreground">Latest Hyperliquid price per token, as posted to Hedera before each trade or settlement.</p>
      {error ? (
        <ErrorNote what="The price log" onRetry={() => refetch()} />
      ) : isPending ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-16" />)}</div>
      ) : rows.length === 0 ? (
        <EmptyNote title="No prices posted yet">Prices appear when the desk next trades or settles.</EmptyNote>
      ) : (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {rows.map(([symbol, p]) => {
            const stale = Date.now() / 1000 - p.ts > STALE_AFTER_S;
            return (
              <li key={symbol} className="rounded-2xl border border-border bg-secondary/40 px-3.5 py-3">
                <p className="flex items-center gap-1.5 text-sm text-muted-foreground"><TokenLogo symbol={symbol} size={16} />{symbol}</p>
                <p className="num text-lg font-light">{formatUsd(p.price)}</p>
                <p className={`num text-xs ${stale ? "text-warning" : "text-muted-foreground"}`}>{timeAgo(p.ts)}{stale && ", stale"}</p>
              </li>
            );
          })}
        </ul>
      )}
    </Panel>
  );
}
