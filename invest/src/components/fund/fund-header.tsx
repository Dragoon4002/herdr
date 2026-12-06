"use client";

import type { ReactNode } from "react";
import { Bot, Pause } from "lucide-react";
import { hashscan } from "@/config/chain";
import { useAgentProfile } from "@/hooks/queries";
import { formatAmount, formatSignedPercent, formatUsdE8, shortAddress, usdFromE8 } from "@/lib/format";
import { parseUaid } from "@/lib/hcs";
import type { Fund } from "@/lib/reads";
import { ExternalLink } from "@/components/fund-bits";
import { NumberTicker } from "@/components/ui/number-ticker";

function Divider() {
  return <div className="hidden h-10 w-px bg-white/20 sm:block" aria-hidden="true" />;
}

function HeroStat({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col-reverse">
      <dt className="text-sm text-white/60">{label}</dt>
      <dd className="num text-2xl font-bold">{children}</dd>
    </div>
  );
}

function Banner({ fund, back }: { fund: Fund; back: ReactNode }) {
  const sinceInception = usdFromE8(fund.sharePriceUsd) - 1;
  return (
    <div className="relative w-full overflow-hidden rounded-2xl p-6 text-white sm:p-10">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/banner.png" alt="" width={1500} height={500} className="absolute inset-0 h-full w-full object-cover object-right" />
      <div className="absolute inset-0 bg-black/40" />
      <div className="relative z-10 space-y-4">
        {back}
        <div className="flex flex-wrap items-center gap-3">
          <h1 id="fund-name" className="min-w-0 text-3xl font-bold tracking-tight [overflow-wrap:anywhere] sm:text-4xl">{fund.name}</h1>
          <span className="rounded-full border border-white/20 px-3 py-0.5 text-sm text-white/80">{fund.symbol}</span>
          {fund.paused && (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-red-500/20 px-3 py-1 text-xs font-medium text-red-300">
              <Pause className="size-3.5" aria-hidden="true" /> Paused: deposits and trading halted, exit still open
            </span>
          )}
        </div>
        <p className="max-w-lg text-base text-white/80">An AI-run vault on Hedera. The AI trades within the mandate; it can never withdraw.</p>
        <dl className="flex flex-wrap items-center gap-x-8 gap-y-4 pt-2">
          <HeroStat label="Net asset value">{formatUsdE8(fund.navUsd, { compact: true })}</HeroStat>
          <Divider />
          <HeroStat label="Since inception"><span className={sinceInception >= 0 ? "text-emerald-400" : "text-red-300"}>{formatSignedPercent(sinceInception)}</span></HeroStat>
          <Divider />
          <HeroStat label="Investors waiting to settle">{fund.pending.investors.toString()}</HeroStat>
        </dl>
      </div>
    </div>
  );
}

// Ghost StatsDisplay: two large figures split by a hairline.
function StatsDisplay({ fund }: { fund: Fund }) {
  return (
    <dl className="flex flex-col gap-6 rounded-2xl border border-border bg-card p-6 sm:flex-row sm:items-start">
      <div className="flex-1">
        <dt className="mb-2 text-sm text-muted-foreground">Share price</dt>
        <dd className="text-4xl font-medium text-foreground tabular-nums">
          $<NumberTicker value={usdFromE8(fund.sharePriceUsd)} startValue={1} decimalPlaces={4} />
        </dd>
      </div>
      <div className="hidden h-18 w-px self-center bg-border sm:block" aria-hidden="true" />
      <div className="flex-1">
        <dt className="mb-2 text-sm text-muted-foreground">Shares outstanding</dt>
        <dd className="num text-4xl font-medium text-foreground">{formatAmount(fund.totalSupply, 18, 0)}</dd>
        <dd className="num mt-1 text-xs text-muted-foreground">{formatAmount(fund.pending.redeemShares, 18, 2)} queued for redemption</dd>
      </div>
    </dl>
  );
}

function Identity({ fund }: { fund: Fund }) {
  const { data: profile, isPending } = useAgentProfile(fund.uaid || undefined);
  const { accountId } = parseUaid(fund.uaid);
  return (
    <div className="grid gap-6 rounded-2xl border border-border bg-card p-6 md:grid-cols-[minmax(0,1fr)_auto]">
      <div className="min-w-0">
        <p className="mb-2 text-sm text-muted-foreground">AI identity</p>
        {!fund.uaid ? (
          <p className="text-sm text-muted-foreground">The manager hasn&apos;t published an AI identity for this fund yet.</p>
        ) : (
          <>
            <p className="flex flex-wrap items-center gap-2 font-medium">
              <Bot className="size-4 text-pink" aria-hidden="true" />
              {profile?.displayName ?? (isPending ? "Loading…" : "AI agent")}
              {profile?.model && <span className="rounded-full bg-muted px-2.5 py-0.5 text-xs font-normal text-muted-foreground">{profile.model}</span>}
            </p>
            <p className="mt-1.5 truncate font-mono text-xs text-muted-foreground" title={fund.uaid}>{fund.uaid}</p>
            <p className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm">
              {fund.decisionsTopic && <ExternalLink href={hashscan.topic(fund.decisionsTopic)}>Decisions topic {fund.decisionsTopic}</ExternalLink>}
              {profile?.profileTopic && <ExternalLink href={hashscan.topic(profile.profileTopic)}>Profile {profile.profileTopic}</ExternalLink>}
              {accountId && <ExternalLink href={hashscan.address(accountId)}>Agent account {accountId}</ExternalLink>}
            </p>
          </>
        )}
      </div>
      <dl className="grid content-start gap-2 text-sm">
        {([["Vault", fund.address], ["Manager", fund.manager], ["AI executor", fund.executor]] as const).map(([label, addr]) => (
          <div key={label} className="flex items-baseline justify-between gap-4">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="font-mono text-xs"><ExternalLink href={hashscan.address(addr)}>{shortAddress(addr)}</ExternalLink></dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export function FundHeader({ fund, back }: { fund: Fund; back: ReactNode }) {
  return (
    <section aria-labelledby="fund-name" className="mx-auto max-w-6xl space-y-6 px-4 pt-6 sm:px-6">
      <Banner fund={fund} back={back} />
      <StatsDisplay fund={fund} />
      <Identity fund={fund} />
    </section>
  );
}
