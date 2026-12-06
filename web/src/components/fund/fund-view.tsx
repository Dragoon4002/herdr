"use client";

import { PauseCircle, Plus } from "lucide-react";
import { useState } from "react";
import { ErrorBlock } from "@/components/herd/query-state";
import { HashScanLink } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { useFund, useFunds, useSetActiveFund } from "@/lib/api/queries";
import type { Fund } from "@/lib/api/types";
import { formatUsd, shortId } from "@/lib/format";
import { CreateFundWizard } from "./create-fund-wizard";
import { AllocationPanel, FundActivity, Holdings, IdentityCard, PendingFlows, scanUrl } from "./fund-panels";

const sharePrice = (v: string | number) => `$${Number(v).toFixed(4)}`;

function FundSwitcher({ vault }: { vault: string }) {
  const funds = useFunds();
  const activate = useSetActiveFund();
  if ((funds.data?.length ?? 0) < 2) return null;
  return (
    <Select value={vault} onValueChange={(v) => activate.mutate(v)} disabled={activate.isPending}>
      <SelectTrigger aria-label="Switch fund" className="h-9 w-48">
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

function PausedBadge() {
  return (
    <span className="inline-flex h-7 items-center gap-1.5 rounded-full border border-bear/50 bg-bear/10 px-2.5 text-xs font-semibold text-bear">
      <PauseCircle aria-hidden className="size-3.5" /> Paused
    </span>
  );
}

function NavHeader({ fund, onNewFund }: { fund: Fund; onNewFund: () => void }) {
  return (
    <header className="relative overflow-hidden rounded-2xl border bg-card">
      <div aria-hidden className="absolute inset-x-0 top-0 h-0.5 bg-brass" />
      <div className="flex flex-wrap items-start justify-between gap-4 p-5 sm:p-6">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-3xl font-semibold break-words sm:text-[2.1rem]">{fund.name}</h1>
            <span className="num rounded-md border px-2 py-0.5 text-xs text-muted-foreground">{fund.symbol}</span>
            {fund.paused && <PausedBadge />}
          </div>
          <p className="mt-1 flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
            Vault {shortId(fund.vault)}
            <HashScanLink href={scanUrl(fund, "contract", fund.vault)} label="Vault on HashScan" />
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <FundSwitcher vault={fund.vault} />
          <Button variant="outline" onClick={onNewFund}>
            <Plus aria-hidden /> New fund
          </Button>
        </div>
      </div>
      <dl className="grid grid-cols-2 border-t sm:grid-cols-[minmax(0,1.4fr)_1fr_1fr]">
        <div className="col-span-2 p-5 sm:col-span-1 sm:p-6">
          <dt className="text-sm text-muted-foreground">Net asset value</dt>
          <dd className="num font-heading text-4xl font-semibold tracking-tight sm:text-5xl">{formatUsd(fund.navUsd)}</dd>
        </div>
        <div className="border-t p-5 sm:border-t-0 sm:border-l sm:p-6">
          <dt className="text-sm text-muted-foreground">Share price</dt>
          <dd className="num font-heading text-2xl font-semibold">{sharePrice(fund.sharePriceUsd)}</dd>
        </div>
        <div className="border-t border-l p-5 sm:border-t-0 sm:p-6">
          <dt className="text-sm text-muted-foreground">Investors waiting</dt>
          <dd className="num font-heading text-2xl font-semibold">{fund.pending.investors}</dd>
        </div>
      </dl>
      {fund.paused && (
        <p role="status" className="border-t border-bear/30 bg-bear/5 px-5 py-2.5 text-sm text-bear sm:px-6">
          Trading is paused. The AI cannot trade; investors can still exit in kind.
        </p>
      )}
    </header>
  );
}

function FundDashboard({ fund, onNewFund }: { fund: Fund; onNewFund: () => void }) {
  return (
    <div className="space-y-6">
      <NavHeader fund={fund} onNewFund={onNewFund} />
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_380px]">
        <div className="min-w-0 space-y-6">
          <Holdings fund={fund} />
          <FundActivity fund={fund} />
        </div>
        <div className="min-w-0 space-y-6">
          <PendingFlows fund={fund} />
          <AllocationPanel fund={fund} />
          <IdentityCard fund={fund} />
        </div>
      </div>
    </div>
  );
}

function DashboardSkeleton() {
  return (
    <div role="status" aria-busy="true" aria-label="Loading your fund" className="space-y-6">
      <Skeleton className="h-48 w-full rounded-2xl bg-raised" />
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_380px]">
        <Skeleton className="h-72 w-full bg-raised" />
        <Skeleton className="h-72 w-full bg-raised" />
      </div>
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
