"use client";

import { Bot, Radar, User, Users, type LucideIcon } from "lucide-react";
import { motion } from "motion/react";
import Link from "next/link";
import { useState } from "react";
import { listItem, stagger } from "@/components/motion/variants";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { AssetMark, VerdictPill } from "@/components/herd/signals";
import { useDecisions } from "@/lib/api/queries";
import type { DecisionSummary } from "@/lib/api/types";
import { parseSource, type SourceKind } from "@/lib/sources";
import { cn } from "@/lib/utils";

const FILTERS: { id: SourceKind | "all"; label: string }[] = [
  { id: "all", label: "All" },
  { id: "committee", label: "Committee" },
  { id: "rule", label: "Monitors" },
  { id: "agent", label: "Connected agents" },
  { id: "user", label: "You" },
];

export const SOURCE_ICON: Record<SourceKind, LucideIcon> = { committee: Users, rule: Radar, agent: Bot, user: User };

const dayLabel = (iso: string) => new Date(iso).toLocaleDateString("en-US", { weekday: "long", month: "short", day: "numeric" });
const timeLabel = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

function groupByDay(list: DecisionSummary[]) {
  const groups = new Map<string, DecisionSummary[]>();
  for (const d of list) groups.set(dayLabel(d.created_at), [...(groups.get(dayLabel(d.created_at)) ?? []), d]);
  return [...groups];
}

function Row({ d }: { d: DecisionSummary }) {
  const source = parseSource(d.source);
  const Icon = SOURCE_ICON[source.kind];
  return (
    <motion.li variants={listItem} className="relative pl-8">
      <span aria-hidden className="absolute top-5 left-[11px] size-2.5 rounded-full border-2 border-background bg-brass" />
      <Link href={`/decisions/${d.id}`} className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl border bg-card px-4 py-3 transition-colors hover:border-brass/60">
        <time dateTime={d.created_at} className="num w-12 text-sm text-muted-foreground">
          {timeLabel(d.created_at)}
        </time>
        <AssetMark symbol={d.asset} />
        <span className="min-w-0 flex-1">
          <span className="block font-medium">{d.asset}</span>
          <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Icon aria-hidden className="size-3.5" /> {source.label}
          </span>
        </span>
        <VerdictPill verdict={d.verdict} />
        <span className="num w-10 text-right text-xs text-muted-foreground">#{d.id}</span>
      </Link>
    </motion.li>
  );
}

export function DecisionsView() {
  const decisions = useDecisions();
  const [filter, setFilter] = useState<(typeof FILTERS)[number]["id"]>("all");

  return (
    <>
      <PageHeader title="Decisions" description="Every committee run, what started it and what it decided. Each one is logged to Hedera Consensus Service." />
      <div role="radiogroup" aria-label="Filter by source" className="mb-5 flex flex-wrap gap-2">
        {FILTERS.map((f) => (
          <button
            key={f.id}
            type="button"
            role="radio"
            aria-checked={filter === f.id}
            onClick={() => setFilter(f.id)}
            className={cn("rounded-full border px-3 py-1 text-sm", filter === f.id ? "border-brass bg-brass/10 text-brass" : "text-muted-foreground hover:border-foreground/30")}
          >
            {f.label}
          </button>
        ))}
      </div>
      <QueryState query={decisions} label="decisions">
        {(list) => {
          const shown = filter === "all" ? list : list.filter((d) => parseSource(d.source).kind === filter);
          if (!shown.length) {
            return (
              <EmptyBlock title="No decisions here yet" action={<Link href="/" className="text-sm text-brass hover:underline">Ask the advisor about an asset</Link>}>
                Decisions appear when you ask about an asset, a monitor fires or a connected agent asks for analysis.
              </EmptyBlock>
            );
          }
          return (
            <div className="space-y-8">
              {groupByDay(shown).map(([day, items]) => (
                <section key={day} aria-label={day}>
                  <h2 className="mb-3 text-sm font-normal text-muted-foreground">{day}</h2>
                  <motion.ol variants={stagger()} initial="initial" animate="enter" className="relative space-y-2 before:absolute before:top-2 before:bottom-2 before:left-[15px] before:w-px before:bg-border">
                    {items.map((d) => (
                      <Row key={d.id} d={d} />
                    ))}
                  </motion.ol>
                </section>
              ))}
            </div>
          );
        }}
      </QueryState>
    </>
  );
}
