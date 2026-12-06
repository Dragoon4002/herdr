"use client";

import Link from "next/link";
import { Ticker } from "@/components/motion/ticker";
import { Panel } from "@/components/herd/panel";
import { EventList } from "@/components/shell/event-feed";
import { useState } from "react";
import { LiveCommittee } from "@/components/committee/live-committee";
import { useApprovals, usePortfolio, useTokens } from "@/lib/api/queries";
import { formatUsd } from "@/lib/format";

function DeskCommittee() {
  const tokens = useTokens();
  const [asset, setAsset] = useState("HBAR");
  const options = (tokens.data ?? []).filter((t) => t.kind === "native" || t.kind === "crypto" || t.kind === "stock");
  const kind = options.find((t) => t.symbol === asset)?.kind === "stock" ? "stock" : "crypto";
  const picker = (
    <label className="mb-3 flex items-center gap-2 text-sm text-muted-foreground">
      Asset
      <select value={asset} onChange={(e) => setAsset(e.target.value)} className="h-8 rounded-md border bg-raised px-2 text-foreground">
        {(options.some((t) => t.symbol === asset) ? options : [{ symbol: asset }, ...options]).map((t) => (
          <option key={t.symbol}>{t.symbol}</option>
        ))}
      </select>
    </label>
  );
  return <LiveCommittee asset={asset} kind={kind} picker={picker} />;
}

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
      <DeskCommittee />
      <Panel title="Latest activity" bodyClassName="p-2">
        <EventList limit={5} />
      </Panel>
    </aside>
  );
}
