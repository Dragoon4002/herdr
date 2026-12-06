"use client";

import { TriangleAlert } from "lucide-react";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Delta } from "@/components/herd/signals";
import type { BacktestReport as Report } from "@/lib/api/types";
import { formatPct, formatUsd } from "@/lib/format";
import { PALETTE } from "@/lib/palette";

const shortDate = (iso: string) => new Date(iso).toLocaleDateString("en-US", { month: "short", day: "numeric" });

function Stat({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="rounded-xl bg-raised p-3">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="num mt-0.5 font-heading text-xl font-semibold">{children}</dd>
    </div>
  );
}

export function BacktestReport({ report }: { report: Report }) {
  const data = report.equity.map(([ts, value]) => ({ ts, value }));
  return (
    <div className="space-y-5">
      <dl className="grid grid-cols-2 gap-2.5 sm:grid-cols-5">
        <Stat label="Return">
          <Delta value={report.pnl_pct}>{formatPct(report.pnl_pct, 1)}</Delta>
        </Stat>
        <Stat label="Sharpe">{report.sharpe.toFixed(2)}</Stat>
        <Stat label="Max drawdown">
          <span className="text-bear">-{report.max_drawdown_pct.toFixed(1)}%</span>
        </Stat>
        <Stat label="Win rate">{Math.round(report.win_rate * 100)}%</Stat>
        <Stat label="Trades">{report.trades}</Stat>
      </dl>
      <figure>
        <div className="h-64" role="img" aria-label={`Equity curve from ${formatUsd(data[0]?.value ?? 0)} to ${formatUsd(data.at(-1)?.value ?? 0)}`}>
          <ResponsiveContainer>
            <AreaChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
              <defs>
                <linearGradient id="equity-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={PALETTE.brass} stopOpacity={0.35} />
                  <stop offset="100%" stopColor={PALETTE.brass} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid stroke={PALETTE.grid} vertical={false} />
              <XAxis dataKey="ts" tickFormatter={shortDate} stroke={PALETTE.text} fontSize={12} tickLine={false} axisLine={false} minTickGap={40} />
              <YAxis stroke={PALETTE.text} fontSize={12} tickLine={false} axisLine={false} width={64} tickFormatter={(v) => `$${(v / 1000).toFixed(1)}k`} domain={["auto", "auto"]} />
              <Tooltip
                labelFormatter={(l) => shortDate(String(l))}
                formatter={(v) => [formatUsd(Number(v)), "Equity"]}
                contentStyle={{ background: "var(--popover)", border: "1px solid var(--border)", borderRadius: 8 }}
              />
              <Area type="monotone" dataKey="value" stroke={PALETTE.brass} strokeWidth={2} fill="url(#equity-fill)" />
            </AreaChart>
          </ResponsiveContainer>
        </div>
        <figcaption className="mt-1 text-xs text-muted-foreground">Equity of a $10,000 paper account, fees and slippage included.</figcaption>
      </figure>
      {report.warnings.length > 0 && (
        <ul aria-label="Backtest warnings" className="space-y-1.5">
          {report.warnings.map((w) => (
            <li key={w} className="flex gap-2 text-sm">
              <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0 text-brass" />
              {w}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
