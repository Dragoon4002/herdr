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
import { cn } from "@/lib/utils";
import { RollingNumber } from "@/components/ui/rolling-text";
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

function Stat({ label, value, className }: { label: string; value: string; className?: string }) {
  return (
    <div className={cn("min-w-0 max-sm:basis-full", className)}>
      <dt className="mb-2 text-sm text-muted-foreground">{label}</dt>
      <dd className="num text-4xl font-medium tracking-tight">
        <span className="sr-only">{value}</span>
        <span aria-hidden>
          <RollingNumber value={value} />
        </span>
      </dd>
    </div>
  );
}

function NavHeader({ fund, onNewFund }: { fund: Fund; onNewFund: () => void }) {
  return (
    <header>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-3xl font-semibold tracking-tight break-words sm:text-4xl">{fund.name}</h1>
            <span className="rounded-full border px-2.5 py-0.5 text-xs font-medium text-muted-foreground">{fund.symbol}</span>
            {fund.paused && <PausedBadge />}
          </div>
          <p className="mt-2 flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground">
            <span className="font-mono text-xs">Vault {shortId(fund.vault)}</span>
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
      <dl className="mt-8 flex flex-wrap items-start gap-y-6">
        <Stat label="Net asset value" value={formatUsd(fund.navUsd)} />
        <span aria-hidden className="mx-8 hidden h-16 w-px self-center bg-border sm:block" />
        <Stat label="Share price" value={sharePrice(fund.sharePriceUsd)} />
        <span aria-hidden className="mx-8 hidden h-16 w-px self-center bg-border md:block" />
        <Stat label="Investors waiting" value={String(fund.pending.investors)} className="max-md:hidden" />
      </dl>
      {fund.paused && (
        <p role="status" className="mt-6 rounded-xl border border-bear/30 bg-bear/5 px-4 py-2.5 text-sm text-bear">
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
