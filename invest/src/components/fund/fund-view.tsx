"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { isAddress, type Address } from "viem";
import { ArrowLeft } from "lucide-react";
import { useFund } from "@/hooks/queries";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorNote } from "@/components/states";
import { FundTitle, Identity, KeyStats, PriceCard } from "./fund-header";
import { Holdings } from "./holdings";
import { LiveMarks } from "./live-marks";
import { DecisionFeed } from "./decision-feed";
import { PriceLog } from "./price-log";
import { Mandate } from "./mandate";
import { InvestPanel } from "./invest-panel";

function BackLink() {
  return (
    <Link href="/" className="inline-flex items-center gap-1.5 rounded-full text-sm text-muted-foreground transition-colors hover:text-foreground">
      <ArrowLeft className="size-4" aria-hidden="true" /> All funds
    </Link>
  );
}

const PAGE = "w-full px-4 pb-24 pt-10 md:px-6";

export function FundSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading fund" className={PAGE}>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_440px]">
        <div className="space-y-4">
          <Skeleton className="h-9 w-64" />
          <Skeleton className="h-80 rounded-3xl" />
          <Skeleton className="h-28 rounded-[32px]" />
        </div>
        <Skeleton className="h-96 rounded-[28px]" />
      </div>
    </div>
  );
}

function NotFound({ message }: { message: string }) {
  return (
    <div className="mx-auto max-w-xl px-4 py-24 text-center sm:px-6">
      <h1 className="text-3xl font-light tracking-[-0.03em]">Fund not found</h1>
      <p className="mt-3 text-muted-foreground [overflow-wrap:anywhere]">{message}</p>
      <Link href="/" className="mt-8 inline-flex rounded-full bg-primary px-6 py-2.5 text-sm font-medium text-primary-foreground hover:bg-primary/90">Browse open funds</Link>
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
      : <div className={PAGE}><ErrorNote what="This fund" onRetry={() => refetch()} /></div>;
  }
  return (
    <div className={PAGE}>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_440px]">
        <section aria-labelledby="fund-name" className="min-w-0 space-y-4">
          <BackLink />
          <FundTitle fund={fund} />
          <PriceCard fund={fund} />
          <KeyStats fund={fund} />
          <Holdings fund={fund} />
          <LiveMarks fund={fund} />
          <DecisionFeed topic={fund.decisionsTopic} />
          <div className="grid gap-4 xl:grid-cols-2">
            <Mandate fund={fund} />
            <PriceLog />
          </div>
          <Identity fund={fund} />
        </section>
        <aside className="space-y-3 lg:sticky lg:top-24 lg:self-start" aria-label="Invest">
          <InvestPanel fund={fund} />
        </aside>
      </div>
    </div>
  );
}
