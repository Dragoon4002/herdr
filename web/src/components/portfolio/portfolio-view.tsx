"use client";

import Link from "next/link";
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts";
import { Ticker } from "@/components/motion/ticker";
import { PageHeader, Panel } from "@/components/herd/panel";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { AssetMark, Delta, ModeBadge } from "@/components/herd/signals";
import { Flash, LivePrice } from "@/components/markets/live-price";
import { useTicks } from "@/hooks/use-ticks";
import { usePortfolio, useTokens } from "@/lib/api/queries";
import type { Portfolio } from "@/lib/api/types";
import { formatPct, formatPrice, formatQty, formatUsd, fromUnits } from "@/lib/format";
import { SERIES_COLORS } from "@/lib/palette";

export interface Holding {
  asset: string;
  value: number;
}

function holdings(p: Portfolio, prices: Record<string, number>): Holding[] {
  const positions = p.positions.map((pos) => ({ asset: pos.asset, value: Number(fromUnits(pos.qty, pos.decimals)) * (prices[pos.asset] ?? Number(pos.px)) }));
  const cash = p.cash.map((c) => ({ asset: `${c.asset} cash`, value: Number(fromUnits(c.amount, c.decimals)) * (c.asset === "USDC" ? 1 : (prices[c.asset] ?? 0)) }));
  return [...positions, ...cash].filter((h) => h.value > 0).toSorted((a, b) => b.value - a.value);
}

export function Allocation({ data }: { data: Holding[] }) {
  const total = data.reduce((s, h) => s + h.value, 0);
  return (
    <div className="grid items-center gap-4 sm:grid-cols-[180px_1fr]">
      <div className="h-[180px]" role="img" aria-label="Allocation donut chart; values are listed beside it">
        <ResponsiveContainer>
          <PieChart>
            <Pie data={data} dataKey="value" nameKey="asset" innerRadius={56} outerRadius={84} paddingAngle={2} stroke="none" isAnimationActive>
              {data.map((h, i) => (
                <Cell key={h.asset} fill={SERIES_COLORS[i % SERIES_COLORS.length]} />
              ))}
            </Pie>
            <Tooltip
              formatter={(v) => formatUsd(Number(v))}
              contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: 8 }}
              itemStyle={{ color: "var(--foreground)" }}
            />
          </PieChart>
        </ResponsiveContainer>
      </div>
      <ul className="space-y-1.5 text-sm">
        {data.map((h, i) => (
          <li key={h.asset} className="flex items-center gap-2">
            <span aria-hidden className="size-2.5 rounded-sm" style={{ background: SERIES_COLORS[i % SERIES_COLORS.length] }} />
            <AssetMark symbol={h.asset.split(" ")[0]} size="xs" />
            <span className="flex-1">{h.asset}</span>
            <span className="num text-muted-foreground">{((h.value / total) * 100).toFixed(1)}%</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Positions({ portfolio }: { portfolio: Portfolio }) {
  const tokens = useTokens();
  const ticks = useTicks(portfolio.positions.map((p) => p.asset));
  if (!portfolio.positions.length) {
    return (
      <EmptyBlock title="No open positions" action={<Link href="/" className="text-sm text-brass hover:underline">Ask the advisor for an idea</Link>}>
        Cash is all you hold right now.
      </EmptyBlock>
    );
  }
  return (
    <div className="-mx-4 overflow-x-auto">
      <table className="w-full min-w-[640px] text-sm">
        <thead className="text-left text-xs text-muted-foreground">
          <tr className="border-b">
            <th scope="col" className="px-4 pb-2.5">Asset</th>
            <th scope="col" className="pb-2.5 text-right">Quantity</th>
            <th scope="col" className="pb-2.5 text-right">Avg cost</th>
            <th scope="col" className="pb-2.5 text-right">Price</th>
            <th scope="col" className="pb-2.5 text-right">Value</th>
            <th scope="col" className="px-4 pb-2.5 text-right">P&amp;L</th>
          </tr>
        </thead>
        <tbody>
          {portfolio.positions.map((p) => {
            const px = Number(ticks[p.asset]?.px ?? p.px);
            const qty = Number(fromUnits(p.qty, p.decimals));
            const cost = qty * Number(p.avg_cost);
            const pnl = qty * px - cost;
            const kind = tokens.data?.find((t) => t.symbol === p.asset)?.kind;
            return (
              <tr key={p.asset} className="border-b last:border-0">
                <td className="px-4 py-2.5">
                  <Link href={`/markets/${p.asset}`} className="flex items-center gap-2.5 hover:text-brass">
                    <AssetMark symbol={p.asset} kind={kind} size="sm" /> {p.asset}
                  </Link>
                </td>
                <td className="num py-2.5 text-right">{formatQty(p.qty, p.decimals)}</td>
                <td className="num py-2.5 text-right text-muted-foreground">{formatPrice(p.avg_cost)}</td>
                <td className="py-2.5 text-right">
                  <LivePrice tick={ticks[p.asset]} fallback={p.px} />
                </td>
                <td className="py-2.5 text-right">
                  <Flash value={qty * px}>{formatUsd(qty * px)}</Flash>
                </td>
                <td className="px-4 py-2.5 text-right">
                  <Delta value={pnl}>
                    {formatUsd(pnl)} <span className="text-xs opacity-80">{formatPct((pnl / cost) * 100, 1)}</span>
                  </Delta>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function Summary({ portfolio }: { portfolio: Portfolio }) {
  const pnl = portfolio.positions.reduce((s, p) => s + Number(p.pnl), 0);
  const usdc = portfolio.cash.find((c) => c.asset === "USDC");
  return (
    <div className="grid gap-4 sm:grid-cols-3">
      <Panel>
        <p className="text-sm text-muted-foreground">Equity</p>
        <p className="mt-1 font-heading text-3xl font-normal">
          <Ticker value={Number(portfolio.equity)} format={formatUsd} className="num" />
        </p>
      </Panel>
      <Panel>
        <p className="text-sm text-muted-foreground">Unrealized P&amp;L</p>
        <p className="mt-1 font-heading text-3xl font-normal">
          <Delta value={pnl}>
            <Ticker value={pnl} format={formatUsd} />
          </Delta>
        </p>
      </Panel>
      <Panel>
        <p className="text-sm text-muted-foreground">Cash (USDC)</p>
        <p className="num mt-1 font-heading text-3xl font-normal">{usdc ? formatUsd(fromUnits(usdc.amount, usdc.decimals)) : "$0.00"}</p>
      </Panel>
    </div>
  );
}

export function PortfolioView() {
  const portfolio = usePortfolio();
  const ticks = useTicks(portfolio.data ? [...new Set([...portfolio.data.positions.map((p) => p.asset), "HBAR"])] : []);
  const prices = Object.fromEntries(Object.entries(ticks).map(([k, t]) => [k, Number(t.px)]));

  return (
    <>
      <PageHeader
        title="Portfolio"
        description={
          portfolio.data?.mode === "live"
            ? "Real balances on Hedera mainnet."
            : "Paper portfolio: virtual money, live mainnet prices, simulated fills. Your real wallet is untouched."
        }
        actions={<ModeBadge mode={portfolio.data?.mode} />}
      />
      <QueryState query={portfolio} label="portfolio">
        {(p) => (
          <div className="space-y-6">
            <Summary portfolio={p} />
            <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_380px]">
              <Panel title="Positions">
                <Positions portfolio={p} />
              </Panel>
              <Panel title="Allocation">
                <Allocation data={holdings(p, prices)} />
              </Panel>
            </div>
          </div>
        )}
      </QueryState>
    </>
  );
}
