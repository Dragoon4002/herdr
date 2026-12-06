"use client";

import { Code2, FileJson, Plus } from "lucide-react";
import Link from "next/link";
import { toast } from "sonner";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { Delta } from "@/components/herd/signals";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useMode, useStopStrategy, useStrategies } from "@/lib/api/queries";
import type { Strategy, StrategyStatus } from "@/lib/api/types";
import { formatUsd, timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";
import { GoLiveDialog } from "./go-live-dialog";

const STATUS_STYLE: Record<StrategyStatus, string> = {
  backtest: "border-sky/50 text-sky",
  paper: "border-dashed border-brass text-brass",
  live: "border-bear bg-bear/15 text-bear",
  stopped: "border-border text-muted-foreground",
};

function StopButton({ strategy }: { strategy: Strategy }) {
  const stop = useStopStrategy();
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="ghost" size="sm" aria-label={`Stop ${strategy.name}`}>
          Stop
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Stop {strategy.name}?</AlertDialogTitle>
          <AlertDialogDescription>It stops generating signals. Open positions it created stay open; close them from the portfolio.</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Keep running</AlertDialogCancel>
          <AlertDialogAction onClick={() => stop.mutate(strategy.id, { onSuccess: () => toast.success(`${strategy.name} stopped.`), onError: (e) => toast.error(errorMessage(e)) })}>
            Stop strategy
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function StrategyCard({ strategy, live }: { strategy: Strategy; live: boolean }) {
  const KindIcon = strategy.kind === "python" ? Code2 : FileJson;
  const stats = strategy.paper_stats;
  return (
    <li className="flex flex-col rounded-2xl border bg-card p-5">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-heading text-lg font-semibold break-words">{strategy.name}</h2>
          <p className="mt-0.5 flex items-center gap-1.5 text-xs text-muted-foreground">
            <KindIcon aria-hidden className="size-3.5" /> {strategy.kind === "python" ? "Python" : "JSON spec"}
            {strategy.spec && <span>on {strategy.spec.assets.join(", ")}</span>}
          </p>
        </div>
        <span className={cn("shrink-0 rounded-full border px-2 py-0.5 text-xs font-semibold capitalize", STATUS_STYLE[strategy.status])}>{strategy.status}</span>
      </div>
      {stats && stats.days > 0 ? (
        <dl className="mt-4 grid grid-cols-4 gap-2 text-sm">
          <div>
            <dt className="text-xs text-muted-foreground">Days</dt>
            <dd className="num font-medium">{stats.days}</dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Trades</dt>
            <dd className="num font-medium">{stats.trades}</dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">P&amp;L</dt>
            <dd>
              <Delta value={Number(stats.pnl)}>{formatUsd(stats.pnl)}</Delta>
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">Max DD</dt>
            <dd className="num font-medium">{stats.max_drawdown_pct}%</dd>
          </div>
        </dl>
      ) : (
        <p className="mt-4 text-sm text-muted-foreground">No paper results yet.</p>
      )}
      <div className="mt-auto flex flex-wrap items-center justify-between gap-2 pt-5">
        <span className="text-xs text-muted-foreground">{strategy.last_signal_at ? `Last signal ${timeAgo(strategy.last_signal_at)}` : "No signals yet"}</span>
        {strategy.status !== "stopped" && (
          <div className="flex gap-1">
            {strategy.status === "paper" && !live && stats && (
              <GoLiveDialog
                stats={[{ name: strategy.name, stats }]}
                trigger={
                  <Button variant="outline" size="sm" className="border-bear/50 text-bear">
                    Go live
                  </Button>
                }
              />
            )}
            <StopButton strategy={strategy} />
          </div>
        )}
      </div>
    </li>
  );
}

export function StrategiesView() {
  const strategies = useStrategies();
  const mode = useMode();
  return (
    <>
      <PageHeader
        title="Strategies"
        description="Rules that watch the market for you. Every strategy is backtested, then runs in paper until you decide to go live."
        actions={
          <Button asChild className="h-10">
            <Link href="/strategies/new">
              <Plus aria-hidden /> New strategy
            </Link>
          </Button>
        }
      />
      <QueryState
        query={strategies}
        label="strategies"
        isEmpty={(s) => !s.length}
        empty={
          <EmptyBlock title="No strategies yet" action={<Link href="/strategies/new" className="text-sm text-brass hover:underline">Describe one in plain English</Link>}>
            Write what you want in a sentence, see the backtest, then let it run in paper.
          </EmptyBlock>
        }
      >
        {(list) => (
          <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {list.map((s) => (
              <StrategyCard key={s.id} strategy={s} live={mode.data?.current === "live"} />
            ))}
          </ul>
        )}
      </QueryState>
    </>
  );
}
