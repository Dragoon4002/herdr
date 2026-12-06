"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { isAddress, type Address } from "viem";
import { ArrowLeft } from "lucide-react";
import { useFund } from "@/hooks/queries";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorNote } from "@/components/states";
import { FundHeader } from "./fund-header";
import { Holdings } from "./holdings";
import { DecisionFeed } from "./decision-feed";
import { PriceLog } from "./price-log";
import { Mandate } from "./mandate";
import { InvestPanel } from "./invest-panel";

function BackLink() {
  return (
    <Link href="/" className="inline-flex items-center gap-1.5 rounded-md text-sm text-lichen hover:text-bone">
      <ArrowLeft className="size-4" aria-hidden="true" /> All funds
    </Link>
  );
}

export function FundSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading fund">
      <div className="bg-pine">
        <div className="mx-auto max-w-6xl space-y-5 px-4 py-10 sm:px-6">
          <Skeleton className="h-4 w-20 bg-pine-800" />
          <Skeleton className="h-10 w-72 max-w-full bg-pine-800" />
          <div className="flex gap-8"><Skeleton className="h-12 w-32 bg-pine-800" /><Skeleton className="h-12 w-32 bg-pine-800" /></div>
        </div>
      </div>
      <div className="mx-auto grid max-w-6xl gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_380px]">
        <Skeleton className="h-72 rounded-2xl bg-card" />
        <Skeleton className="h-96 rounded-2xl bg-card" />
      </div>
    </div>
  );
}

function NotFound({ message }: { message: string }) {
  return (
    <>
      <div className="bg-pine"><div className="mx-auto max-w-6xl px-4 py-6 sm:px-6"><BackLink /></div></div>
      <div className="mx-auto max-w-xl px-4 py-20 text-center sm:px-6">
        <h1 className="text-3xl font-semibold">Fund not found</h1>
        <p className="mt-3 text-muted-foreground">{message}</p>
        <Link href="/" className="mt-6 inline-flex rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-pine-800">Browse open funds</Link>
      </div>
    </>
  );
}

export function FundView() {
  const raw = useSearchParams().get("address") ?? "";
  const address = isAddress(raw) ? (raw as Address) : undefined;
  const { data: fund, isPending, error, refetch } = useFund(address);
  if (!address) return <NotFound message="This link doesn't include a valid fund address. Pick a fund from the list instead." />;
  if (isPending) return <FundSkeleton />;
  if (error || !fund) {
    return /returned no data|0x\b|not a contract/i.test(String(error))
      ? <NotFound message={`There is no Herdr fund at ${address} on Hedera testnet.`} />
      : <div className="mx-auto max-w-6xl px-4 py-16 sm:px-6"><ErrorNote what="This fund" onRetry={() => refetch()} /></div>;
  }
  return (
    <>
      <FundHeader fund={fund} back={<BackLink />} />
      <div className="mx-auto grid max-w-6xl gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_380px] lg:items-start">
        <div className="order-2 min-w-0 space-y-6 lg:order-1">
          <Holdings fund={fund} />
          <DecisionFeed topic={fund.decisionsTopic} />
          <PriceLog />
        </div>
        <aside className="order-1 space-y-6 lg:sticky lg:top-24 lg:order-2" aria-label="Invest">
          <InvestPanel fund={fund} />
          <Mandate fund={fund} />
        </aside>
      </div>
    </>
  );
}
