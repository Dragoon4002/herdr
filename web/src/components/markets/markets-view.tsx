"use client";

import Link from "next/link";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { AssetMark } from "@/components/herd/signals";
import { Flash } from "@/components/markets/live-price";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useHTokens } from "@/lib/api/queries";
import type { HToken } from "@/lib/api/types";
import { bareSymbol, formatPrice, shortId } from "@/lib/format";

const TABS = [
  { id: "crypto", label: "Crypto" },
  { id: "stock", label: "Stocks" },
  { id: "index", label: "Index" },
] as const;

export const priceSource = (t: Pick<HToken, "source" | "kind">) => (t.kind === "stable" ? "Fixed at $1.00" : `Hyperliquid ${t.source}`);

function MarketRows({ tokens }: { tokens: HToken[] }) {
  return (
    <div className="overflow-x-auto rounded-xl border">
      <table className="w-full text-sm">
        <thead className="text-left text-muted-foreground">
          <tr className="border-b bg-accent/30">
            <th scope="col" className="hidden w-12 px-4 py-3 sm:table-cell">#</th>
            <th scope="col" className="px-4 py-3 sm:pl-0">Name</th>
            <th scope="col" className="hidden py-3 sm:table-cell">Price source</th>
            <th scope="col" className="hidden py-3 md:table-cell">Contract</th>
            <th scope="col" className="px-4 py-3 text-right">Price</th>
          </tr>
        </thead>
        <tbody>
          {tokens.map((t, i) => (
            <tr key={t.symbol} className="border-b transition-colors last:border-0 hover:bg-accent/50">
              <td className="hidden px-4 py-4 text-muted-foreground sm:table-cell">{i + 1}</td>
              <td className="px-4 py-4 sm:pl-0">
                <Link href={`/markets/${bareSymbol(t.symbol)}`} className="flex items-center gap-3 rounded-md hover:text-brass">
                  <AssetMark symbol={bareSymbol(t.symbol)} kind={t.kind} />
                  <span className="min-w-0">
                    <span className="block">{t.symbol}</span>
                    <span className="block truncate text-xs text-muted-foreground sm:hidden">{priceSource(t)}</span>
                  </span>
                </Link>
              </td>
              <td className="hidden py-4 text-muted-foreground sm:table-cell">{priceSource(t)}</td>
              <td className="hidden py-4 font-mono text-xs text-muted-foreground md:table-cell">{shortId(t.address)}</td>
              <td className="num px-4 py-4 text-right">
                <span className="inline-flex items-center gap-1.5">
                  {t.stale && <span className="rounded bg-brass/15 px-1.5 text-xs text-brass">stale</span>}
                  <Flash value={Number(t.price)}>{`$${formatPrice(t.price)}`}</Flash>
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function MarketsView() {
  const tokens = useHTokens();
  return (
    <>
      <PageHeader
        title="Markets"
        description="The h-tokens your fund can hold on Hedera testnet. Prices follow Hyperliquid, including its xyz stock and index perps, and update live."
      />
      <Tabs defaultValue="crypto">
        <TabsList className="mb-4">
          {TABS.map((t) => (
            <TabsTrigger key={t.id} value={t.id} className="px-5">
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {TABS.map((t) => (
          <TabsContent key={t.id} value={t.id}>
            <QueryState query={tokens} label="markets" skeleton={<SkeletonRows rows={6} />}>
              {(list) => {
                const rows = list.filter((x) => x.kind === t.id);
                return rows.length ? (
                  <MarketRows tokens={rows} />
                ) : (
                  <EmptyBlock title={`No ${t.label.toLowerCase()} tokens yet`}>None are deployed in this group on testnet.</EmptyBlock>
                );
              }}
            </QueryState>
          </TabsContent>
        ))}
      </Tabs>
    </>
  );
}
