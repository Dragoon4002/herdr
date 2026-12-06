"use client";

import { Clock, Star } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { AssetMark } from "@/components/herd/signals";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useStored } from "@/hooks/use-stored";
import { useTicks, type LiveTick } from "@/hooks/use-ticks";
import { usePrice, useTokens } from "@/lib/api/queries";
import type { SodaxToken } from "@/lib/api/types";
import { DEFAULT_WATCHLIST, PREF } from "@/lib/prefs";
import { cn } from "@/lib/utils";
import { LivePrice } from "./live-price";
import { useStocksNotice } from "./stocks-notice";

const TABS = [
  { id: "crypto", label: "Crypto", kinds: ["native", "crypto"] },
  { id: "stocks", label: "Stocks", kinds: ["stock"] },
  { id: "stables", label: "Stables", kinds: ["stable"] },
] as const;

function MarketHoursNote({ stock }: { stock: string }) {
  const price = usePrice(stock);
  if (price.data?.market_open !== false) return null;
  return (
    <p className="mb-3 flex items-start gap-2 rounded-lg border border-brass/40 bg-brass/5 px-3 py-2 text-sm">
      <Clock aria-hidden className="mt-0.5 size-4 shrink-0 text-brass" />
      US markets are closed. Tokenized stocks still trade on Hedera, but the oracle price is frozen until the open, so expect a gap.
    </p>
  );
}

function PriceCell({ asset, tick }: { asset: string; tick?: LiveTick }) {
  const price = usePrice(asset);
  return (
    <span className="inline-flex items-center gap-1.5">
      {price.data?.stale && !tick && <span className="rounded bg-brass/15 px-1.5 text-xs text-brass">stale</span>}
      <LivePrice tick={tick} fallback={price.data?.px} />
    </span>
  );
}

interface RowsProps {
  tokens: SodaxToken[];
  watchlist: string[];
  onToggle: (t: SodaxToken) => void;
}

function MarketRows({ tokens, watchlist, onToggle }: RowsProps) {
  const ticks = useTicks(tokens.map((t) => t.symbol));
  const sorted = tokens.toSorted((a, b) => Number(watchlist.includes(b.symbol)) - Number(watchlist.includes(a.symbol)));
  return (
    <div className="overflow-x-auto rounded-xl border bg-card">
      <table className="w-full text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr className="border-b">
            <th scope="col" className="w-10 py-2.5 pl-4 font-medium">
              <span className="sr-only">Watchlist</span>
            </th>
            <th scope="col" className="py-2.5 font-medium">Asset</th>
            <th scope="col" className="py-2.5 text-right font-medium">Price</th>
            <th scope="col" className="hidden py-2.5 pr-4 text-right font-medium sm:table-cell">Trades against</th>
          </tr>
        </thead>
        <tbody>
          {sorted.map((t) => {
            const watched = watchlist.includes(t.symbol);
            return (
              <tr key={t.symbol} className="border-b last:border-0 hover:bg-raised/60">
                <td className="py-2 pl-4">
                  <button
                    type="button"
                    aria-pressed={watched}
                    aria-label={watched ? `Remove ${t.symbol} from watchlist` : `Add ${t.symbol} to watchlist`}
                    onClick={() => onToggle(t)}
                    className="grid size-8 place-items-center rounded-md hover:bg-raised"
                  >
                    <Star aria-hidden className={cn("size-4", watched ? "fill-brass text-brass" : "text-muted-foreground")} />
                  </button>
                </td>
                <td className="py-2">
                  <Link href={`/markets/${t.symbol}`} className="flex items-center gap-3 rounded-md hover:text-brass">
                    <AssetMark symbol={t.symbol} kind={t.kind} />
                    <span className="min-w-0">
                      <span className="block font-medium">{t.symbol}</span>
                      <span className="block truncate text-xs text-muted-foreground">{t.name}</span>
                    </span>
                  </Link>
                </td>
                <td className="py-2 pr-4 text-right font-medium sm:pr-0">
                  <PriceCell asset={t.symbol} tick={ticks[t.symbol]} />
                </td>
                <td className="hidden py-2 pr-4 text-right text-muted-foreground sm:table-cell">{t.tradable_quotes.join(", ")}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function MarketsView() {
  const tokens = useTokens();
  const firstStock = tokens.data?.find((x) => x.kind === "stock")?.symbol;
  const [tab, setTab] = useState<(typeof TABS)[number]["id"]>("crypto");
  const [watchlist, setWatchlist] = useStored(PREF.watchlist, DEFAULT_WATCHLIST);
  const notice = useStocksNotice();

  const toggle = (t: SodaxToken) => {
    const flip = () => setWatchlist(watchlist.includes(t.symbol) ? watchlist.filter((s) => s !== t.symbol) : [...watchlist, t.symbol]);
    if (t.kind === "stock" && !watchlist.includes(t.symbol)) notice.guard(flip);
    else flip();
  };

  return (
    <>
      <PageHeader title="Markets" description="Everything here trades on Hedera mainnet: tokens on SaucerSwap, tokenized stocks through SODAX. Prices stream live." />
      <Tabs value={tab} onValueChange={(v) => setTab(v as typeof tab)}>
        <TabsList className="mb-4 h-10">
          {TABS.map((t) => (
            <TabsTrigger key={t.id} value={t.id} className="px-4">
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {TABS.map((t) => (
          <TabsContent key={t.id} value={t.id}>
            {t.id === "stocks" && firstStock && <MarketHoursNote stock={firstStock} />}
            <QueryState query={tokens} label="markets" skeleton={<SkeletonRows rows={6} />}>
              {(list) => {
                const rows = list.filter((x) => (t.kinds as readonly string[]).includes(x.kind));
                return rows.length ? (
                  <MarketRows tokens={rows} watchlist={watchlist} onToggle={toggle} />
                ) : (
                  <EmptyBlock title={`No ${t.label.toLowerCase()} available`}>SODAX lists nothing in this group on Hedera right now.</EmptyBlock>
                );
              }}
            </QueryState>
          </TabsContent>
        ))}
      </Tabs>
      {notice.dialog}
    </>
  );
}
