"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQueries } from "@tanstack/react-query";
import type { Address } from "viem";
import { isDeployed, USE_MOCKS } from "@/config/chain";
import { useAgentProfile, useFund, useFundAddresses } from "@/hooks/queries";
import { formatSharePrice, formatSignedPercent, formatUsdE8, shortAddress, sinceInception as sinceInceptionOf, usdFromE8 } from "@/lib/format";
import { fetchFund, type Fund } from "@/lib/reads";
import { cn } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";
import { AiBadge, AllocationBar, allocation, FundIcon, TokenLogo } from "@/components/fund-bits";
import { ErrorNote } from "@/components/states";

const COLS = 6;
const fundHref = (address: string) => `/fund?address=${address}`;
const sinceInception = (f: Fund) => sinceInceptionOf(f.sharePriceUsd);

function FundRow({ address, rank }: { address: Address; rank: number }) {
  const router = useRouter();
  const { data: fund, isPending, error, refetch } = useFund(address);
  const { data: profile } = useAgentProfile(fund?.uaid);
  if (isPending) return <RowSkeleton />;
  if (error || !fund) {
    return <tr><td colSpan={COLS} className="px-6 py-3"><ErrorNote what={`Fund ${shortAddress(address)}`} onRetry={() => refetch()} /></td></tr>;
  }
  const slices = allocation(fund.holdings);
  const perf = sinceInception(fund);
  const go = () => router.push(fundHref(fund.address));
  return (
    <tr tabIndex={0} onClick={go} onKeyDown={(e) => e.key === "Enter" && go()} className="h-16 cursor-pointer transition-colors hover:bg-secondary/40 focus-visible:bg-secondary/40 [&>td]:px-4">
      <td className="pl-6">
        <div className="flex items-center gap-3">
          <FundIcon seed={rank} className="size-[26px]" />
          <div className="min-w-0">
            <div className="max-w-[16rem] truncate text-[15px]" title={fund.name}>{fund.name}</div>
            <div className="text-xs text-muted-foreground">
              {fund.symbol} · {shortAddress(fund.address)}
              {fund.paused && <span className="ml-2 rounded-md border border-destructive/30 bg-destructive/10 px-1.5 text-[11px] text-destructive">Paused</span>}
            </div>
          </div>
        </div>
      </td>
      <td className="w-48">
        <AllocationBar slices={slices} className="h-1.5" />
        {slices.length ? (
          <ul className="mt-1.5 flex items-center gap-2 overflow-hidden text-[11px] text-muted-foreground">
            {slices.slice(0, 3).map((s) => <li key={s.symbol} className="flex shrink-0 items-center gap-1"><TokenLogo symbol={s.symbol} size={14} />{s.symbol}</li>)}
          </ul>
        ) : (
          <p className="mt-1.5 truncate text-[11px] text-muted-foreground">Awaiting first deposit</p>
        )}
      </td>
      <td><AiBadge uaid={fund.uaid} name={profile?.displayName} /></td>
      <td className="num text-right">{formatUsdE8(fund.navUsd, { compact: true })}</td>
      <td className="num text-right">{formatSharePrice(fund.sharePriceUsd)}</td>
      <td className={cn("num pr-6 text-right", perf >= 0 ? "text-positive" : "text-destructive")}>{formatSignedPercent(perf)}</td>
    </tr>
  );
}

function RowSkeleton() {
  return (
    <tr className="h-16" aria-hidden="true">
      <td colSpan={COLS} className="px-6"><Skeleton className="h-8 w-full" /></td>
    </tr>
  );
}

function Body({ addresses, isPending, error, onRetry }: { addresses?: Address[]; isPending: boolean; error: Error | null; onRetry: () => void }) {
  if (error) return <tr><td colSpan={COLS} className="p-4"><ErrorNote what="The fund list" onRetry={onRetry} /></td></tr>;
  if (isPending || !addresses) return <>{[0, 1, 2].map((i) => <RowSkeleton key={i} />)}</>;
  if (addresses.length === 0) {
    return (
      <tr>
        <td colSpan={COLS} className="py-10 text-center text-muted-foreground">
          {isDeployed || USE_MOCKS
            ? "No funds yet. When a manager launches one from the Herdr desk, it appears here within a minute."
            : "The fund factory isn't configured on this site yet. Funds appear here once its address is set."}
        </td>
      </tr>
    );
  }
  return <>{addresses.map((a, i) => <FundRow key={a} address={a} rank={i + 1} />)}</>;
}

function best(funds: Fund[], score: (f: Fund) => number) {
  return funds.reduce<Fund | null>((m, f) => (m === null || score(f) > score(m) ? f : m), null);
}

// nearly "highlight" cards: label strip on a tinted shell, value on the inner card
function Highlights({ addresses, loading }: { addresses: Address[]; loading: boolean }) {
  const funds = useQueries({ queries: addresses.map((a) => ({ queryKey: ["fund", a], queryFn: () => fetchFund(a) })) })
    .flatMap((q) => (q.data ? [q.data] : []));
  const cards = [
    { title: "Largest fund by NAV", fund: best(funds, (f) => usdFromE8(f.navUsd)), value: (f: Fund) => formatUsdE8(f.navUsd, { compact: true }), tone: "" },
    { title: "Best since inception", fund: best(funds, sinceInception), value: (f: Fund) => formatSignedPercent(sinceInception(f)), tone: "text-positive" },
  ];
  return (
    <section aria-label="Highlights" className="grid gap-4 pb-14 md:grid-cols-2">
      {cards.map(({ title, fund, value, tone }) => (
        <article key={title} className="rounded-[22px] bg-secondary/40">
          <p className="px-6 pt-2.5 text-[15px] text-muted-foreground">{title}</p>
          <div className="mt-3 rounded-[22px] border border-white/10 bg-card p-6">
            {fund ? (
              <Link href={fundHref(fund.address)} className="flex items-center justify-between gap-3">
                <span className="flex min-w-0 items-center gap-2.5">
                  <FundIcon seed={addresses.indexOf(fund.address) + 1} className="size-[26px]" />
                  <span className="truncate text-[22px] font-light leading-none tracking-tight">{fund.name}</span>
                </span>
                <span className={cn("num text-[22px] font-light", tone)}>{value(fund)}</span>
              </Link>
            ) : loading || addresses.length > 0 ? (
              <Skeleton className="h-7 w-full" />
            ) : (
              <p className="text-sm text-muted-foreground">No funds yet.</p>
            )}
          </div>
        </article>
      ))}
    </section>
  );
}

export function FundList() {
  const { data: addresses, isPending, error, refetch } = useFundAddresses();
  return (
    <div id="funds" className="scroll-mt-20 px-4 pb-8 md:px-6">
      <Highlights addresses={addresses ?? []} loading={isPending} />
      <section aria-labelledby="funds-title" className="space-y-4">
        <div className="flex flex-wrap items-baseline justify-between gap-3 px-1">
          <h2 id="funds-title" className="text-[22px] font-normal tracking-tight">Open funds</h2>
          <p className="text-sm text-muted-foreground">Live from the Hedera fund factory</p>
        </div>
        <div className="overflow-hidden rounded-3xl border border-white/10 bg-card shadow-[0_8px_40px_rgba(0,0,0,0.25)]">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[820px] border-collapse text-sm">
              <thead>
                <tr className="border-b border-border bg-secondary/40 text-[13px] text-muted-foreground [&>th]:px-4 [&>th]:py-3 [&>th]:font-normal">
                  <th scope="col" className="pl-6 text-left">Fund</th>
                  <th scope="col" className="text-left">Holdings</th>
                  <th scope="col" className="text-left">AI agent</th>
                  <th scope="col" className="text-right">NAV</th>
                  <th scope="col" className="text-right">Share price</th>
                  <th scope="col" className="pr-6 text-right">Since inception</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                <Body addresses={addresses} isPending={isPending} error={error} onRetry={() => refetch()} />
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>
  );
}
