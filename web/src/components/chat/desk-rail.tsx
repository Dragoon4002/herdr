"use client";

import Link from "next/link";
import { Ticker } from "@/components/motion/ticker";
import { Panel } from "@/components/herd/panel";
import { EventList } from "@/components/shell/event-feed";
import { useApprovals, usePortfolio } from "@/lib/api/queries";
import { formatUsd } from "@/lib/format";

export function DeskRail() {
  const portfolio = usePortfolio();
  const approvals = useApprovals();
  const pnl = portfolio.data?.positions.reduce((sum, p) => sum + Number(p.pnl), 0) ?? 0;
  const pending = approvals.data?.length ?? 0;

  return (
    <aside aria-label="Desk summary" className="space-y-4">
      <Panel>
        <p className="text-sm text-muted-foreground">Equity ({portfolio.data?.mode ?? "…"})</p>
        <p className="mt-1 font-heading text-3xl font-semibold">
          {portfolio.data ? <Ticker value={Number(portfolio.data.equity)} format={formatUsd} className="num" /> : "—"}
        </p>
        <p className={pnl >= 0 ? "num mt-1 text-sm text-bull" : "num mt-1 text-sm text-bear"}>
          {pnl >= 0 ? "Up" : "Down"} {formatUsd(Math.abs(pnl))} on open positions
        </p>
        <Link href="/portfolio" className="mt-3 inline-block text-sm text-brass hover:underline">
          Open portfolio
        </Link>
      </Panel>
      {pending > 0 && (
        <Link href="/approvals" className="block rounded-xl border border-brass/50 bg-brass/10 p-4 transition-colors hover:bg-brass/15">
          <p className="font-semibold text-brass">
            {pending} trade{pending > 1 ? "s" : ""} waiting for you
          </p>
          <p className="mt-0.5 text-sm text-muted-foreground">Above your approval threshold. They expire if you do nothing.</p>
        </Link>
      )}
      <Panel title="Latest activity" bodyClassName="p-2">
        <EventList limit={5} />
      </Panel>
    </aside>
  );
}
