"use client";

import Link from "next/link";
import { ChevronRight, Pause } from "lucide-react";
import type { Address } from "viem";
import { isDeployed, USE_MOCKS } from "@/config/chain";
import { useAgentProfile, useFund, useFundAddresses } from "@/hooks/queries";
import { formatSharePrice, formatSignedPercent, formatUsdE8, usdFromE8 } from "@/lib/format";
import { Skeleton } from "@/components/ui/skeleton";
import { AiBadge, AllocationBar, allocation } from "@/components/fund-bits";
import { ErrorNote } from "@/components/states";

const ROW = "grid grid-cols-2 items-center gap-x-4 gap-y-3 px-5 py-5 sm:px-6 md:grid-cols-[minmax(0,2.2fr)_1fr_1fr_minmax(0,1.6fr)_20px]";

function FundRow({ address }: { address: Address }) {
  const { data: fund, isPending, error, refetch } = useFund(address);
  const { data: profile } = useAgentProfile(fund?.uaid);
  if (isPending) return <RowSkeleton />;
  if (error || !fund) {
    return <li className="px-5 py-5 sm:px-6"><ErrorNote what={`Fund ${address}`} onRetry={() => refetch()} /></li>;
  }
  const slices = allocation(fund.holdings);
  const sinceInception = usdFromE8(fund.sharePriceUsd) - 1;
  return (
    <li>
      <Link href={`/fund?address=${fund.address}`} className={`${ROW} group transition-colors hover:bg-muted/60 focus-visible:bg-muted/60`}>
        <div className="col-span-2 min-w-0 md:col-span-1">
          <p className="flex min-w-0 items-center gap-2">
            <span className="truncate font-heading text-lg font-semibold" title={fund.name}>{fund.name}</span>
            <span className="shrink-0 text-sm text-muted-foreground">{fund.symbol}</span>
          </p>
          <div className="mt-1.5 flex flex-wrap items-center gap-2">
            <AiBadge uaid={fund.uaid} name={profile?.displayName} />
            {fund.paused && (
              <span className="inline-flex items-center gap-1 rounded-full bg-bear/10 px-2 py-0.5 text-xs font-medium text-bear">
                <Pause className="size-3" aria-hidden="true" /> Paused
              </span>
            )}
          </div>
        </div>
        <div>
          <p className="text-xs text-muted-foreground md:sr-only">NAV</p>
          <p className="num font-medium">{formatUsdE8(fund.navUsd, { compact: true })}</p>
        </div>
        <div>
          <p className="text-xs text-muted-foreground md:sr-only">Share price</p>
          <p className="num font-medium">{formatSharePrice(fund.sharePriceUsd)}</p>
          <p className={`num text-xs ${sinceInception >= 0 ? "text-bull" : "text-bear"}`}>{formatSignedPercent(sinceInception)}<span className="sr-only"> since inception</span></p>
        </div>
        <div className="col-span-2 min-w-0 md:col-span-1">
          <AllocationBar slices={slices} />
          <p className="mt-1.5 truncate text-xs text-muted-foreground">
            {slices.length ? slices.slice(0, 4).map((s) => s.symbol).join("  ") : "All cash, awaiting first deposit"}
          </p>
        </div>
        <ChevronRight className="hidden size-5 text-muted-foreground transition-transform group-hover:translate-x-0.5 md:block" aria-hidden="true" />
      </Link>
    </li>
  );
}

function RowSkeleton() {
  return (
    <li className={ROW} aria-hidden="true">
      <div className="col-span-2 space-y-2 md:col-span-1"><Skeleton className="h-5 w-48" /><Skeleton className="h-4 w-28" /></div>
      <Skeleton className="h-5 w-20" />
      <Skeleton className="h-5 w-16" />
      <Skeleton className="col-span-2 h-2 md:col-span-1" />
    </li>
  );
}

function Header() {
  return (
    <div className={`${ROW} hidden border-b py-3 text-sm text-muted-foreground md:grid`} aria-hidden="true">
      <span>Fund</span><span>NAV</span><span>Share price</span><span>Holdings</span><span />
    </div>
  );
}

function Empty() {
  return (
    <div className="px-6 py-14 text-center">
      <p className="font-heading text-lg font-semibold">No funds yet</p>
      <p className="mx-auto mt-1 max-w-md text-sm text-muted-foreground">
        {isDeployed || USE_MOCKS
          ? "When a manager launches a fund from the Herdr desk, it appears here within a minute."
          : "The fund factory isn't deployed to this site yet. Funds appear here once its address is configured."}
      </p>
    </div>
  );
}

export function FundList() {
  const { data: addresses, isPending, error, refetch } = useFundAddresses();
  return (
    <section aria-labelledby="funds" className="mx-auto max-w-6xl px-4 pt-14 sm:px-6">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <h2 id="funds" className="text-2xl font-semibold sm:text-3xl">Open funds</h2>
        <p className="text-sm text-muted-foreground">Live from the Hedera fund factory</p>
      </div>
      <div className="mt-6 overflow-hidden rounded-2xl border bg-card" aria-busy={isPending}>
        <Header />
        {error ? (
          <div className="p-6"><ErrorNote what="The fund list" onRetry={() => refetch()} /></div>
        ) : isPending ? (
          <ul className="divide-y">{[0, 1, 2].map((i) => <RowSkeleton key={i} />)}</ul>
        ) : addresses.length === 0 ? (
          <Empty />
        ) : (
          <ul className="divide-y">{addresses.map((a) => <FundRow key={a} address={a} />)}</ul>
        )}
      </div>
    </section>
  );
}
