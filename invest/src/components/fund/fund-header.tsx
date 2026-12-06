"use client";

import type { ReactNode } from "react";
import { Bot, Pause } from "lucide-react";
import { hashscan } from "@/config/chain";
import { useAgentProfile } from "@/hooks/queries";
import { formatAmount, formatSharePrice, formatSignedPercent, formatUsdE8, shortAddress, usdFromE8 } from "@/lib/format";
import { parseUaid } from "@/lib/hcs";
import type { Fund } from "@/lib/reads";
import { ExternalLink } from "@/components/fund-bits";

function Figure({ label, value, hint }: { label: string; value: ReactNode; hint?: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-lichen">{label}</dt>
      <dd className="num mt-1 font-heading text-3xl font-semibold tracking-tight text-bone sm:text-4xl">{value}</dd>
      {hint && <dd className="num mt-1 text-sm">{hint}</dd>}
    </div>
  );
}

function Party({ label, address }: { label: string; address: string }) {
  return (
    <div className="flex min-w-0 items-baseline gap-2">
      <dt className="text-lichen">{label}</dt>
      <dd className="min-w-0 font-mono text-bone">
        <ExternalLink href={hashscan.address(address)} className="decoration-pine-700">{shortAddress(address)}</ExternalLink>
      </dd>
    </div>
  );
}

function Identity({ uaid, topic }: { uaid: string; topic: string }) {
  const { data: profile, isPending } = useAgentProfile(uaid || undefined);
  if (!uaid) {
    return <p className="text-sm text-lichen">The manager hasn&apos;t published an AI identity for this fund yet.</p>;
  }
  const { accountId } = parseUaid(uaid);
  return (
    <div className="min-w-0">
      <p className="flex items-center gap-2 font-medium text-bone">
        <Bot className="size-4 text-brass" aria-hidden="true" />
        {profile?.displayName ?? (isPending ? "Loading AI identity…" : "AI agent")}
        {profile?.model && <span className="truncate text-sm font-normal text-lichen">{profile.model}</span>}
      </p>
      <p className="mt-1.5 truncate font-mono text-xs text-lichen" title={uaid}>{uaid}</p>
      <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm text-bone">
        {topic && <ExternalLink href={hashscan.topic(topic)} className="decoration-pine-700">Decisions topic {topic}</ExternalLink>}
        {profile?.profileTopic && <ExternalLink href={hashscan.topic(profile.profileTopic)} className="decoration-pine-700">Profile {profile.profileTopic}</ExternalLink>}
        {accountId && <ExternalLink href={hashscan.address(accountId)} className="decoration-pine-700">Agent account {accountId}</ExternalLink>}
      </p>
    </div>
  );
}

export function FundHeader({ fund, back }: { fund: Fund; back: ReactNode }) {
  const sinceInception = usdFromE8(fund.sharePriceUsd) - 1;
  return (
    <section className="contour bg-pine text-bone" aria-labelledby="fund-name">
      <div className="mx-auto max-w-6xl px-4 pb-10 pt-6 sm:px-6">
        {back}
        <div className="mt-6 flex flex-wrap items-center gap-3">
          <h1 id="fund-name" className="min-w-0 text-3xl font-semibold [overflow-wrap:anywhere] sm:text-[2.6rem]">{fund.name}</h1>
          <span className="rounded-md bg-pine-800 px-2 py-0.5 font-mono text-sm text-lichen">{fund.symbol}</span>
          {fund.paused && (
            <span className="inline-flex items-center gap-1.5 rounded-full bg-[#f2707c]/15 px-2.5 py-1 text-sm font-medium text-[#f6a3ab]">
              <Pause className="size-3.5" aria-hidden="true" /> Paused by manager: deposits and trading halted, exit still open
            </span>
          )}
        </div>
        <dl className="mt-8 grid grid-cols-2 gap-6 sm:grid-cols-4">
          <Figure label="Net asset value" value={formatUsdE8(fund.navUsd, { compact: true })} />
          <Figure
            label="Share price"
            value={formatSharePrice(fund.sharePriceUsd)}
            hint={<span className={sinceInception >= 0 ? "text-[#4fd1a0]" : "text-[#f6a3ab]"}>{formatSignedPercent(sinceInception)} since inception</span>}
          />
          <Figure label="Shares outstanding" value={formatAmount(fund.totalSupply, 18, 0)} />
          <Figure
            label="Waiting to settle"
            value={formatUsdE8(fund.pending.depositUsdc * 100n, { compact: true })}
            hint={<span className="text-lichen">{fund.pending.investors.toString()} investor{fund.pending.investors === 1n ? "" : "s"} · {formatAmount(fund.pending.redeemShares, 18, 2)} shares to redeem</span>}
          />
        </dl>
        <div className="mt-8 grid gap-6 border-t border-pine-700 pt-6 md:grid-cols-[minmax(0,1fr)_auto]">
          <Identity uaid={fund.uaid} topic={fund.decisionsTopic} />
          <dl className="grid content-start gap-1.5 text-sm">
            <Party label="Vault" address={fund.address} />
            <Party label="Manager" address={fund.manager} />
            <Party label="AI executor" address={fund.executor} />
          </dl>
        </div>
      </div>
    </section>
  );
}
