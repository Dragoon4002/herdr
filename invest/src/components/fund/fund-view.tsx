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
    <Link href="/" className="inline-flex items-center gap-1.5 rounded-full text-sm text-white/70 hover:text-white">
      <ArrowLeft className="size-4" aria-hidden="true" /> All funds
    </Link>
  );
}

export function FundSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading fund" className="mx-auto max-w-6xl space-y-6 px-4 pt-6 sm:px-6">
      <Skeleton className="h-64 rounded-2xl bg-card" />
      <Skeleton className="h-28 rounded-2xl bg-card" />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
        <Skeleton className="h-72 rounded-2xl bg-card" />
        <Skeleton className="h-96 rounded-2xl bg-card" />
      </div>
    </div>
  );
}

function NotFound({ message }: { message: string }) {
  return (
    <div className="mx-auto max-w-xl px-4 py-24 text-center sm:px-6">
      <h1 className="text-3xl font-semibold tracking-tight">Fund not found</h1>
      <p className="mt-3 text-muted-foreground [overflow-wrap:anywhere]">{message}</p>
      <Link href="/" className="mt-8 inline-flex rounded-full bg-[#e2a9f1] px-6 py-2.5 text-sm font-semibold text-gray-900 hover:opacity-90">Browse open funds</Link>
    </div>
  );
}

export function FundView() {
  const raw = useSearchParams().get("address") ?? "";
  const address = isAddress(raw) ? (raw as Address) : undefined;
  const { data: fund, isPending, error, refetch } = useFund(address);
  if (!address) return <NotFound message="This link doesn't include a valid fund address. Pick a fund from the list instead." />;
  if (isPending) return <FundSkeleton />;
  if (error || !fund) {
    return error?.name === "ContractFunctionExecutionError" || /returned no data/i.test(String(error))
      ? <NotFound message={`There is no Herdr fund at ${address} on Hedera testnet.`} />
      : <div className="mx-auto max-w-6xl px-4 py-16 sm:px-6"><ErrorNote what="This fund" onRetry={() => refetch()} /></div>;
  }
  return (
    <>
      <FundHeader fund={fund} back={<BackLink />} />
      <div className="mx-auto grid max-w-6xl gap-6 px-4 py-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_400px] lg:items-start">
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
