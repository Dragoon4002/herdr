"use client";

import Link from "next/link";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState, SkeletonRows } from "@/components/herd/query-state";
import { AssetMark } from "@/components/herd/signals";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useHTokens } from "@/lib/api/queries";
import type { HToken } from "@/lib/api/types";
import { bareSymbol, formatPrice } from "@/lib/format";

const TABS = [
  { id: "crypto", label: "Crypto" },
  { id: "stock", label: "Stocks" },
  { id: "index", label: "Index" },
] as const;

export const priceSource = (t: Pick<HToken, "source" | "kind">) => (t.kind === "stable" ? "Fixed at $1.00" : `Hyperliquid ${t.source}`);

function MarketRows({ tokens }: { tokens: HToken[] }) {
  return (
    <div className="overflow-x-auto rounded-xl border bg-card">
      <table className="w-full text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr className="border-b">
            <th scope="col" className="py-2.5 pl-4 font-medium">Asset</th>
            <th scope="col" className="hidden py-2.5 font-medium sm:table-cell">Price source</th>
            <th scope="col" className="py-2.5 pr-4 text-right font-medium">Price</th>
          </tr>
        </thead>
        <tbody>
          {tokens.map((t) => (
            <tr key={t.symbol} className="border-b last:border-0 hover:bg-raised/60">
              <td className="py-2 pl-4">
                <Link href={`/markets/${bareSymbol(t.symbol)}`} className="flex items-center gap-3 rounded-md hover:text-brass">
                  <AssetMark symbol={bareSymbol(t.symbol)} kind={t.kind} />
                  <span className="min-w-0">
                    <span className="block font-medium">{t.symbol}</span>
                    <span className="block truncate text-xs text-muted-foreground sm:hidden">{priceSource(t)}</span>
                  </span>
                </Link>
              </td>
              <td className="hidden py-2 text-muted-foreground sm:table-cell">{priceSource(t)}</td>
              <td className="num py-2 pr-4 text-right font-medium">
                <span className="inline-flex items-center gap-1.5">
                  {t.stale && <span className="rounded bg-brass/15 px-1.5 text-xs text-brass">stale</span>}${formatPrice(t.price)}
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
        description="The h-tokens your fund can hold on Hedera testnet. Prices follow Hyperliquid, including its xyz stock and index perps, and refresh every 15 seconds."
      />
      <Tabs defaultValue="crypto">
        <TabsList className="mb-4 h-10">
          {TABS.map((t) => (
            <TabsTrigger key={t.id} value={t.id} className="px-4">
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
