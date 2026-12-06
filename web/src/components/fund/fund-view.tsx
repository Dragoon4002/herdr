"use client";

import { PauseCircle, Plus } from "lucide-react";
import { useState } from "react";
import { ErrorBlock } from "@/components/herd/query-state";
import { HashScanLink } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { RollingNumber } from "@/components/ui/rolling-text";
import { useFund, useFunds, useSetActiveFund } from "@/lib/api/queries";
import type { Fund } from "@/lib/api/types";
import { formatUsd, shortId } from "@/lib/format";
import { CreateFundWizard } from "./create-fund-wizard";
import { InvestorsPanel } from "./investors-panel";
import { AllocationPanel, FundActivity, Holdings, IdentityCard, PendingFlows, SharePriceChart, scanUrl, sharePrice } from "./fund-panels";

function FundSwitcher({ vault }: { vault: string }) {
  const funds = useFunds();
  const activate = useSetActiveFund();
  if ((funds.data?.length ?? 0) < 2) return null;
  return (
    <Select value={vault} onValueChange={(v) => activate.mutate(v)} disabled={activate.isPending}>
      <SelectTrigger aria-label="Switch fund" className="h-9 w-48 rounded-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {funds.data!.map((f) => (
          <SelectItem key={f.vault} value={f.vault}>
            {f.name} ({f.symbol})
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function Stat({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="num mt-1 truncate text-xl font-normal sm:text-2xl">
        <span className="sr-only">{value}</span>
        <span aria-hidden>
          <RollingNumber value={value} />
        </span>
      </dd>
      {note && <dd className="mt-0.5 truncate text-xs text-muted-foreground">{note}</dd>}
    </div>
  );
}

function FundHeader({ fund, onNewFund }: { fund: Fund; onNewFund: () => void }) {
  return (
    <header className="flex flex-wrap items-center justify-between gap-3">
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <h1 className="text-2xl font-normal tracking-tight break-words sm:text-3xl">{fund.name}</h1>
          <span className="text-2xl font-light text-muted-foreground sm:text-3xl">{fund.symbol}</span>
          {fund.paused && (
            <span className="inline-flex items-center gap-1 self-center rounded-md border border-bear/30 bg-bear/10 px-2 py-0.5 text-[11px] text-bear">
              <PauseCircle aria-hidden className="size-3" /> Paused
            </span>
          )}
        </div>
        <p className="mt-1.5 flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
          <span className="num">Vault {shortId(fund.vault)}</span>
          <HashScanLink href={scanUrl(fund, "contract", fund.vault)} label="Vault on HashScan" />
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <FundSwitcher vault={fund.vault} />
        <Button variant="outline" onClick={onNewFund}>
          <Plus aria-hidden /> New fund
        </Button>
      </div>
    </header>
  );
}

function FundDashboard({ fund, onNewFund }: { fund: Fund; onNewFund: () => void }) {
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
      <div className="min-w-0 space-y-4">
        <FundHeader fund={fund} onNewFund={onNewFund} />
        {fund.paused && (
          <p role="status" className="rounded-xl border border-bear/30 bg-bear/10 px-3 py-2 text-xs leading-5 text-bear">
            Trading is paused. The AI cannot trade; investors can still exit in kind.
          </p>
        )}
        <SharePriceChart fund={fund} />
        <section aria-label="Fund figures" className="rounded-[32px] bg-brass/[0.06] p-6">
          <dl className="grid grid-cols-2 gap-6 md:grid-cols-3">
            <Stat label="Net asset value" value={formatUsd(fund.navUsd)} note="marked at last price" />
            <Stat label="Share price" value={sharePrice(fund.sharePriceUsd)} note="NAV ÷ shares" />
            <Stat label="Investors waiting" value={String(fund.pending.investors)} note="next settlement" />
          </dl>
        </section>
        <Holdings fund={fund} />
        <div className="grid gap-4 2xl:grid-cols-2">
          <AllocationPanel fund={fund} />
          <FundActivity fund={fund} />
        </div>
      </div>
      <aside className="space-y-3 lg:sticky lg:top-24 lg:self-start">
        <PendingFlows fund={fund} />
        <InvestorsPanel fund={fund} />
        <IdentityCard fund={fund} />
      </aside>
    </div>
  );
}

function DashboardSkeleton() {
  return (
    <div role="status" aria-busy="true" aria-label="Loading your fund" className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
      <div className="space-y-4">
        <Skeleton className="h-9 w-64 bg-raised" />
        <Skeleton className="h-80 w-full rounded-3xl bg-raised" />
        <Skeleton className="h-28 w-full rounded-[32px] bg-raised" />
      </div>
      <Skeleton className="h-96 w-full rounded-[28px] bg-raised" />
    </div>
  );
}

export function FundView() {
  const fund = useFund();
  const [wizardOpen, setWizardOpen] = useState(false);
  if (fund.isPending) return <DashboardSkeleton />;
  if (fund.isError) return <ErrorBlock label="your fund" error={fund.error} onRetry={() => fund.refetch()} />;
  if (wizardOpen || !fund.data) {
    return (
      <CreateFundWizard
        onStarted={() => setWizardOpen(true)}
        onFinished={() => setWizardOpen(false)}
        onCancel={fund.data ? () => setWizardOpen(false) : undefined}
      />
    );
  }
  return <FundDashboard fund={fund.data} onNewFund={() => setWizardOpen(true)} />;
}
