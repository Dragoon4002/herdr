"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import type { Address } from "viem";
import { isDeployed, USE_MOCKS } from "@/config/chain";
import { useAgentProfile, useFund, useFundAddresses } from "@/hooks/queries";
import { formatSharePrice, formatSignedPercent, formatUsdE8, shortAddress, usdFromE8 } from "@/lib/format";
import { Skeleton } from "@/components/ui/skeleton";
import { AiBadge, AllocationBar, allocation, FundIcon } from "@/components/fund-bits";
import { ErrorNote } from "@/components/states";

const HEADERS = ["#", "Fund", "NAV", "Share price", "Holdings", "AI agent", "Vault"];
const CELL = "px-4 py-4";

function FundRow({ address, rank }: { address: Address; rank: number }) {
  const router = useRouter();
  const { data: fund, isPending, error, refetch } = useFund(address);
  const { data: profile } = useAgentProfile(fund?.uaid);
  if (isPending) return <RowSkeleton />;
  if (error || !fund) {
    return <tr><td colSpan={HEADERS.length} className={CELL}><ErrorNote what={`Fund ${shortAddress(address)}`} onRetry={() => refetch()} /></td></tr>;
  }
  const slices = allocation(fund.holdings);
  const sinceInception = usdFromE8(fund.sharePriceUsd) - 1;
  const href = `/fund?address=${fund.address}`;
  return (
    <tr className="cursor-pointer border-b border-border transition-colors last:border-0 hover:bg-accent/50" onClick={() => router.push(href)}>
      <td className={`${CELL} text-sm text-muted-foreground`}>{rank}</td>
      <td className={CELL}>
        <div className="flex min-w-0 items-center gap-3">
          <FundIcon seed={rank} />
          <div className="min-w-0">
            <Link href={href} className="block max-w-[16rem] truncate text-sm font-medium text-foreground hover:underline" title={fund.name} onClick={(e) => e.stopPropagation()}>
              {fund.name}
            </Link>
            <p className="text-xs text-muted-foreground">
              {fund.symbol}
              {fund.paused && <span className="ml-2 rounded-full bg-bear/15 px-2 py-0.5 font-medium text-bear">Paused</span>}
            </p>
          </div>
        </div>
      </td>
      <td className={`${CELL} num text-sm font-medium text-foreground`}>{formatUsdE8(fund.navUsd, { compact: true })}</td>
      <td className={`${CELL} num text-sm`}>
        <span className="font-medium text-foreground">{formatSharePrice(fund.sharePriceUsd)}</span>
        <span className={`ml-2 text-xs font-medium ${sinceInception >= 0 ? "text-emerald-500" : "text-bear"}`}>{formatSignedPercent(sinceInception)}</span>
      </td>
      <td className={`${CELL} w-44`}>
        <AllocationBar slices={slices} />
        <p className="mt-1.5 truncate text-xs text-muted-foreground">{slices.length ? slices.slice(0, 3).map((s) => s.symbol).join(" · ") : "Awaiting first deposit"}</p>
      </td>
      <td className={CELL}><AiBadge uaid={fund.uaid} name={profile?.displayName} /></td>
      <td className={`${CELL} font-mono text-xs text-muted-foreground`}>{shortAddress(fund.address).replace("…", "...")}</td>
    </tr>
  );
}

function RowSkeleton() {
  return (
    <tr className="border-b border-border" aria-hidden="true">
      <td className={CELL}><Skeleton className="h-4 w-4" /></td>
      <td className={CELL}><div className="flex items-center gap-3"><Skeleton className="size-8 rounded-full" /><Skeleton className="h-4 w-36" /></div></td>
      <td className={CELL}><Skeleton className="h-4 w-16" /></td>
      <td className={CELL}><Skeleton className="h-4 w-20" /></td>
      <td className={CELL}><Skeleton className="h-2 w-40" /></td>
      <td className={CELL}><Skeleton className="h-5 w-24 rounded-full" /></td>
      <td className={CELL}><Skeleton className="h-4 w-20" /></td>
    </tr>
  );
}

function Message({ children }: { children: React.ReactNode }) {
  return <tr><td colSpan={HEADERS.length} className="px-6 py-12 text-center text-sm text-muted-foreground">{children}</td></tr>;
}

function Body() {
  const { data: addresses, isPending, error, refetch } = useFundAddresses();
  if (error) return <tr><td colSpan={HEADERS.length} className="p-4"><ErrorNote what="The fund list" onRetry={() => refetch()} /></td></tr>;
  if (isPending) return <>{[0, 1, 2].map((i) => <RowSkeleton key={i} />)}</>;
  if (addresses.length === 0) {
    return (
      <Message>
        {isDeployed || USE_MOCKS
          ? "No funds yet. When a manager launches one from the Herdr desk, it appears here within a minute."
          : "The fund factory isn't configured on this site yet. Funds appear here once its address is set."}
      </Message>
    );
  }
  return <>{addresses.map((a, i) => <FundRow key={a} address={a} rank={i + 1} />)}</>;
}

export function FundList() {
  return (
    <section id="funds" aria-labelledby="funds-title" className="mx-auto max-w-6xl scroll-mt-20 space-y-4 px-4 pt-10 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="funds-title" className="inline-flex items-center rounded-full border border-border bg-card px-5 py-2 text-sm font-medium text-foreground">Open funds</h2>
        <p className="text-sm text-muted-foreground">Live from the Hedera fund factory</p>
      </div>
      <div className="overflow-x-auto rounded-xl border border-border">
        <table className="w-full min-w-[860px]">
          <thead>
            <tr className="border-b border-border bg-accent/30">
              {HEADERS.map((h) => <th key={h} scope="col" className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">{h}</th>)}
            </tr>
          </thead>
          <tbody><Body /></tbody>
        </table>
      </div>
    </section>
  );
}
