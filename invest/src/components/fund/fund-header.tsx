"use client";

import { Bot, Pause } from "lucide-react";
import { hashscan } from "@/config/chain";
import { useAgentProfile, useDecisionFeed } from "@/hooks/queries";
import { useLiveFund } from "@/hooks/use-hyperliquid-mids";
import { formatAmount, formatSharePrice, formatSignedPercent, formatUsd, formatUsdE8, shortAddress, sinceInception, usdFromE8 } from "@/lib/format";
import { parseUaid } from "@/lib/hcs";
import type { Fund } from "@/lib/reads";
import { cn } from "@/lib/utils";
import { Detail, ExternalLink, FundIcon, Panel, Stat } from "@/components/fund-bits";
import { Sparkline } from "@/components/ui/sparkline";
import { Skeleton } from "@/components/ui/skeleton";

export function FundTitle({ fund }: { fund: Fund }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex min-w-0 items-center gap-3">
        <FundIcon seed={1} className="size-9" />
        <h1 id="fund-name" className="min-w-0 truncate text-3xl font-light tracking-[-0.03em]">
          {fund.name} <span className="text-muted-foreground">{fund.symbol}</span>
        </h1>
      </div>
      {fund.paused && (
        <span className="inline-flex items-center gap-1.5 rounded-md border border-destructive/30 bg-destructive/10 px-2 py-0.5 text-[11px] text-destructive">
          <Pause className="size-3" aria-hidden="true" /> Paused: deposits and trading halted, exit still open
        </span>
      )}
    </div>
  );
}

// share price per settlement, oldest first, ending at today's on-chain price
function useSharePriceSeries(fund: Fund) {
  const { data: items, isPending } = useDecisionFeed(fund.decisionsTopic || undefined);
  const settles = (items ?? []).flatMap((i) => (i.kind === "settle" ? [Number(i.settle.share)] : [])).reverse();
  return { series: [1, ...settles, 1 + sinceInception(fund.sharePriceUsd)], loading: !!fund.decisionsTopic && isPending };
}

export function PriceCard({ fund }: { fund: Fund }) {
  const { series, loading } = useSharePriceSeries(fund);
  const perf = sinceInception(fund.sharePriceUsd);
  return (
    <section aria-label="Share price" className="rounded-3xl border border-border bg-card p-6">
      <p className="text-sm text-muted-foreground">Share price</p>
      <p className="num mt-1 flex flex-wrap items-baseline gap-3">
        <span className="text-4xl font-light tracking-[-0.03em]">{formatSharePrice(fund.sharePriceUsd)}</span>
        <span className={cn("text-sm", perf >= 0 ? "text-positive" : "text-destructive")}>{formatSignedPercent(perf)} since inception</span>
      </p>
      {loading ? <Skeleton className="mt-6 h-48 w-full" /> : <Sparkline data={series} area className="mt-6 h-48 w-full" />}
      <p className="mt-3 text-xs text-muted-foreground">Starts at $1.00; one point per settlement posted to Hedera.</p>
    </section>
  );
}

export function KeyStats({ fund }: { fund: Fund }) {
  const live = useLiveFund(fund);
  return (
    <section aria-label="Key figures" className="rounded-[32px] bg-primary/[0.06] p-6">
      <dl className="grid grid-cols-2 gap-6 md:grid-cols-4">
        <Stat label="Net asset value" value={live.live ? formatUsd(live.navUsd) : formatUsdE8(fund.navUsd, { compact: true })} note={live.live ? "live prices" : "connecting…"} />
        <Stat label="Shares outstanding" value={formatAmount(fund.totalSupply, 18, 0)} />
        <Stat label="Queued redemptions" value={formatAmount(fund.pending.redeemShares, 18, 2)} note="shares" />
        <Stat label="Waiting to settle" value={fund.pending.investors.toString()} note="investors" />
      </dl>
    </section>
  );
}

export function Identity({ fund }: { fund: Fund }) {
  const { data: profile, isPending } = useAgentProfile(fund.uaid || undefined);
  const { accountId } = parseUaid(fund.uaid);
  return (
    <Panel title="AI identity" id="identity">
      {!fund.uaid ? (
        <p className="pb-3 text-sm text-muted-foreground">The manager hasn&apos;t published an AI identity for this fund yet.</p>
      ) : (
        <div className="pb-4">
          <p className="flex flex-wrap items-center gap-2">
            <Bot className="size-4 text-primary" aria-hidden="true" />
            {profile?.displayName ?? (isPending ? "Loading…" : "AI agent")}
            {profile?.model && <span className="rounded-full bg-secondary px-2 py-0.5 text-[11px] text-muted-foreground">{profile.model}</span>}
          </p>
          <p className="mt-1.5 truncate font-mono text-xs text-muted-foreground" title={fund.uaid}>{fund.uaid}</p>
        </div>
      )}
      <dl className="grid gap-x-10 lg:grid-cols-2">
        {([["Vault", fund.address, hashscan.contract], ["Manager", fund.manager, hashscan.address], ["AI executor", fund.executor, hashscan.address]] as const).map(([label, addr, href]) => (
          <Detail key={label} label={label}><ExternalLink href={href(addr)} className="font-mono text-xs">{shortAddress(addr)}</ExternalLink></Detail>
        ))}
        {fund.decisionsTopic && <Detail label="Decisions topic"><ExternalLink href={hashscan.topic(fund.decisionsTopic)}>{fund.decisionsTopic}</ExternalLink></Detail>}
        {profile?.profileTopic && <Detail label="Profile topic"><ExternalLink href={hashscan.topic(profile.profileTopic)}>{profile.profileTopic}</ExternalLink></Detail>}
        {accountId && <Detail label="Agent account"><ExternalLink href={hashscan.address(accountId)}>{accountId}</ExternalLink></Detail>}
      </dl>
    </Panel>
  );
}
