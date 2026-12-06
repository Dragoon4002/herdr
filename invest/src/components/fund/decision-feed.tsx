"use client";

import { useState } from "react";
import { ArrowRight, ChevronDown, Scale } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { hashscan } from "@/config/chain";
import { useDecisionFeed } from "@/hooks/queries";
import { formatPercent, shortHash, timeAgo } from "@/lib/format";
import { verdictTone, type DecisionMsg, type SettleMsg, type TimelineItem, type TradeMsg } from "@/lib/hcs";
import { cn } from "@/lib/utils";
import { ExternalLink, Panel, TokenLogo } from "@/components/fund-bits";
import { EmptyNote, ErrorNote } from "@/components/states";
import { Skeleton } from "@/components/ui/skeleton";

const TONE = {
  bull: "bg-bull/12 text-bull ring-bull/25",
  bear: "bg-bear/10 text-bear ring-bear/25",
  neutral: "bg-muted text-muted-foreground ring-border",
};

function Verdict({ verdict }: { verdict: string }) {
  return <span className={cn("rounded-full px-2.5 py-0.5 text-[13px] ring-1", TONE[verdictTone(verdict)])}>{verdict}</span>;
}

function TradeLine({ trade }: { trade: TradeMsg }) {
  return (
    <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg bg-secondary/60 px-3 py-2 text-sm">
      <span className="num flex items-center gap-1.5 font-medium">
        <TokenLogo symbol={trade.in} size={16} /> {trade.amountIn} {trade.in} <ArrowRight className="size-3.5 text-muted-foreground" aria-label="for" /> <TokenLogo symbol={trade.out} size={16} /> {trade.amountOut} {trade.out}
      </span>
      <ExternalLink href={hashscan.tx(trade.tx)} className="ml-auto font-mono text-xs text-muted-foreground">{shortHash(trade.tx)}</ExternalLink>
    </div>
  );
}

const COLLAPSED_COUNT = 3;

function DecisionCard({ d, trade }: { d: DecisionMsg; trade?: TradeMsg }) {
  return (
    <details className="group">
      <summary className="flex cursor-pointer list-none flex-wrap items-center gap-2 [&::-webkit-details-marker]:hidden">
        <Verdict verdict={d.verdict} />
        <span className="flex items-center gap-1.5 text-base"><TokenLogo symbol={d.asset} />{d.asset}</span>
        <span className="num text-sm text-muted-foreground">{formatPercent(d.conf, 0)} confidence</span>
        {d.pUp !== undefined && <span className="num text-sm text-muted-foreground">P(up) {formatPercent(d.pUp, 0)}</span>}
        {trade && <span className="text-sm text-primary">Traded</span>}
        <ChevronDown aria-hidden="true" className="size-4 text-muted-foreground transition-transform group-open:rotate-180" />
      </summary>
      <p className="mt-2 max-w-[68ch] text-[0.95rem] [overflow-wrap:anywhere]">{d.summary}</p>
      {trade ? <TradeLine trade={trade} /> : <p className="mt-2 text-sm text-muted-foreground">No trade placed for this decision.</p>}
      {d.hash && <p className="mt-2 truncate font-mono text-xs text-muted-foreground" title="Hash of the full committee debate">debate {d.hash}</p>}
    </details>
  );
}

function SettleCard({ s }: { s: SettleMsg }) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
      <span className="flex items-center gap-1.5 font-medium"><Scale className="size-4 text-primary" aria-hidden="true" /> Settlement</span>
      <span className="num">NAV ${Number(s.nav).toLocaleString("en-US", { maximumFractionDigits: 2 })}</span>
      <span className="num">Share ${s.share}</span>
      <span className="num text-muted-foreground">{s.deposits} deposits · {s.redemptions} redemptions</span>
      <ExternalLink href={hashscan.tx(s.tx)} className="ml-auto font-mono text-xs text-muted-foreground">{shortHash(s.tx)}</ExternalLink>
    </div>
  );
}

function itemTs(item: TimelineItem) {
  return item.kind === "decision" ? item.decision.ts : item.kind === "trade" ? item.trade.ts : item.settle.ts;
}

function Entry({ item }: { item: TimelineItem }) {
  const dot = item.kind === "decision" ? verdictTone(item.decision.verdict) : "neutral";
  return (
    <>
      <span aria-hidden="true" className={cn("absolute -left-[29px] top-1.5 size-2.5 rounded-full ring-4 ring-card", dot === "bull" ? "bg-bull" : dot === "bear" ? "bg-bear" : "bg-primary")} />
      <p className="num mb-1.5 text-xs text-muted-foreground">
        <time dateTime={new Date(itemTs(item) * 1000).toISOString()}>{timeAgo(itemTs(item))}</time> · <ExternalLink href={hashscan.message(item.at)}>HCS message #{item.seq}</ExternalLink>
      </p>
      {item.kind === "decision" && <DecisionCard d={item.decision} trade={item.trade} />}
      {item.kind === "trade" && <TradeLine trade={item.trade} />}
      {item.kind === "settle" && <SettleCard s={item.settle} />}
    </>
  );
}

function FeedSkeleton() {
  return (
    <div className="space-y-6" aria-hidden="true">
      {[0, 1, 2].map((i) => <div key={i} className="space-y-2"><Skeleton className="h-3 w-24" /><Skeleton className="h-5 w-40" /><Skeleton className="h-10 w-full" /></div>)}
    </div>
  );
}

export function DecisionFeed({ topic, fund }: { topic: string; fund?: string }) {
  const { data: items, isPending, error, refetch } = useDecisionFeed(topic, fund);
  const reduce = useReducedMotion();
  const [expanded, setExpanded] = useState(false);
  const shown = expanded ? items : items?.slice(0, COLLAPSED_COUNT);
  const hidden = (items?.length ?? 0) - COLLAPSED_COUNT;
  const live = (
    <span className="flex items-center gap-2 text-sm text-muted-foreground">
      <span className="relative flex size-2"><span className="absolute inline-flex size-full animate-ping rounded-full bg-bull/60 motion-reduce:hidden" /><span className="relative size-2 rounded-full bg-bull" /></span>
      Live from Hedera
    </span>
  );
  return (
    <Panel title="AI decisions" id="decisions" action={topic ? live : undefined}>
      {!topic ? (
        <EmptyNote title="No decisions topic yet">The manager hasn&apos;t linked an HCS topic, so the AI&apos;s decisions can&apos;t be shown.</EmptyNote>
      ) : error ? (
        <ErrorNote what="The decision feed" onRetry={() => refetch()} />
      ) : isPending ? (
        <FeedSkeleton />
      ) : items.length === 0 ? (
        <EmptyNote title="The AI hasn't decided anything yet">New verdicts land here within seconds of being written to topic {topic}.</EmptyNote>
      ) : (
        <ol className="relative ml-1 border-l pl-6" aria-live="polite" aria-relevant="additions">
          <AnimatePresence initial={false}>
            {shown!.map((item) => (
              <motion.li
                key={item.seq}
                className="relative pb-7 last:pb-0"
                initial={reduce ? false : { opacity: 0, y: -8 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.3, ease: [0.22, 1, 0.36, 1] }}
              >
                <Entry item={item} />
              </motion.li>
            ))}
          </AnimatePresence>
        </ol>
      )}
      {hidden > 0 && (
        <button type="button" aria-expanded={expanded} onClick={() => setExpanded((e) => !e)} className="mt-5 flex w-full items-center justify-center gap-1.5 rounded-full border py-2 text-sm text-muted-foreground transition-colors hover:text-foreground">
          {expanded ? "Show less" : `Show ${hidden} more`}
          <ChevronDown aria-hidden="true" className={cn("size-4 transition-transform", expanded && "rotate-180")} />
        </button>
      )}
    </Panel>
  );
}
