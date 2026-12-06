"use client";

import { ChevronRight, Loader2 } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import { AssetMark } from "@/components/herd/signals";
import { Flash } from "@/components/markets/live-price";
import { useNow } from "@/hooks/use-now";
import { useApprovals, useEventLog, useNews, usePortfolio, useStrategies } from "@/lib/api/queries";
import { committeeRuns, isActive, stepLabel } from "@/lib/committee";
import { formatUsd, timeAgo } from "@/lib/format";

const NEWS_LIMIT = 4;

function RailCard({ title, href, children }: { title: string; href?: string; children: ReactNode }) {
  const heading = (
    <span className="flex items-center justify-between text-sm text-muted-foreground">
      {title}
      {href && <ChevronRight aria-hidden className="size-4" />}
    </span>
  );
  return (
    <section className="rounded-2xl border bg-card/60 p-4">
      {href ? (
        <Link href={href} className="block hover:text-foreground">
          {heading}
        </Link>
      ) : (
        heading
      )}
      <div className="mt-3">{children}</div>
    </section>
  );
}

function PortfolioCard() {
  const portfolio = usePortfolio().data;
  const pending = useApprovals().data?.length ?? 0;
  const pnl = portfolio?.positions.reduce((sum, p) => sum + Number(p.pnl), 0) ?? 0;
  return (
    <RailCard title="Portfolio" href="/portfolio">
      <p className="text-2xl font-light">{portfolio ? <Flash value={Number(portfolio.equity)}>{formatUsd(Number(portfolio.equity))}</Flash> : "—"}</p>
      <p className={pnl >= 0 ? "num mt-0.5 text-sm text-bull" : "num mt-0.5 text-sm text-bear"}>
        {pnl >= 0 ? "+" : "−"}
        {formatUsd(Math.abs(pnl))} open P&amp;L
      </p>
      {pending > 0 && (
        <Link href="/approvals" className="mt-3 block text-sm text-brass hover:underline">
          {pending} trade{pending > 1 ? "s" : ""} awaiting approval
        </Link>
      )}
    </RailCard>
  );
}

function CommitteeCard() {
  const now = useNow(5_000);
  const runs = committeeRuns(useEventLog().data ?? []).slice(0, 3);
  return (
    <RailCard title="Committee" href="/decisions">
      {runs.length === 0 ? (
        <p className="text-sm text-muted-foreground">No analysis yet.</p>
      ) : (
        <ul className="space-y-3">
          {runs.map((run) => {
            const active = isActive(run, now);
            const last = run.steps.at(-1);
            return (
              <li key={run.decisionId} className="flex items-start gap-3">
                <AssetMark symbol={run.asset} size="sm" />
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-1.5 text-sm">
                    {run.asset}
                    {active && <Loader2 aria-label="Running" className="size-3 animate-spin text-brass" />}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">{active ? (last ? stepLabel(last) : "Starting") : (run.verdict ?? run.state)}</p>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </RailCard>
  );
}

function TriggersCard() {
  const armed = (useStrategies().data ?? []).filter((s) => s.status === "paper" || s.status === "live");
  return (
    <RailCard title="Triggers" href="/strategies">
      {armed.length === 0 ? (
        <p className="text-sm text-muted-foreground">No armed strategies.</p>
      ) : (
        <ul className="space-y-2">
          {armed.slice(0, 3).map((s) => (
            <li key={s.id} className="flex items-center justify-between gap-2 text-sm">
              <span className="truncate">{s.name}</span>
              <span className="shrink-0 text-xs text-muted-foreground">{s.last_signal_at ? timeAgo(s.last_signal_at) : s.status}</span>
            </li>
          ))}
        </ul>
      )}
    </RailCard>
  );
}

function NewsCard() {
  const news = (useNews().data ?? []).slice(0, NEWS_LIMIT);
  return (
    <RailCard title="News">
      {news.length === 0 ? (
        <p className="text-sm text-muted-foreground">No headlines yet.</p>
      ) : (
        <ul className="space-y-3">
          {news.map((n) => (
            <li key={n.id}>
              <a href={n.url} target="_blank" rel="noreferrer" className="line-clamp-2 text-sm leading-snug hover:underline">
                {n.title}
              </a>
              <p className="mt-0.5 text-xs text-muted-foreground">
                {n.source} · {timeAgo(n.ts)}
              </p>
            </li>
          ))}
        </ul>
      )}
    </RailCard>
  );
}

export function DeskRail() {
  return (
    <aside aria-label="Desk summary" className="sticky top-20 space-y-3">
      <PortfolioCard />
      <CommitteeCard />
      <TriggersCard />
      <NewsCard />
    </aside>
  );
}
