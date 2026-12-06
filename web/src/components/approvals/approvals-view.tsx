"use client";

import { Hourglass } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { toast } from "sonner";
import { card } from "@/components/motion/variants";
import { PageHeader } from "@/components/herd/panel";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { ActionFacts, describeAction } from "@/components/trade/action-summary";
import { RiskChecks } from "@/components/trade/risk-checks";
import { Button } from "@/components/ui/button";
import { useNow } from "@/hooks/use-now";
import { errorMessage } from "@/lib/api/client";
import { useApprovals, useDecideApproval } from "@/lib/api/queries";
import type { Approval } from "@/lib/api/types";
import { formatCountdown } from "@/lib/format";
import { cn } from "@/lib/utils";

const URGENT_MS = 2 * 60_000;

function ApprovalCard({ approval }: { approval: Approval }) {
  const decide = useDecideApproval();
  const now = useNow();
  const left = Date.parse(approval.expires_at) - now;
  const expired = left <= 0;
  const title = describeAction(approval.action);

  const act = (approve: boolean) =>
    decide.mutate(
      { id: approval.id, approve },
      {
        onSuccess: () => toast.success(approve ? `Approved: ${title}. Sent to the executor.` : `Rejected: ${title}.`),
        onError: (e) => toast.error(errorMessage(e)),
      },
    );

  return (
    <motion.li layout variants={card} initial="initial" animate="enter" exit="exit">
      <article aria-label={title} className="rounded-2xl border border-brass/40 bg-card">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3.5">
          <h2 className="font-heading text-xl font-semibold">{title}</h2>
          <span
            className={cn("num inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-sm", left < URGENT_MS ? "bg-bear/15 text-bear" : "bg-raised text-muted-foreground")}
            aria-label={expired ? "Expired" : `Expires in ${formatCountdown(left)}`}
          >
            <Hourglass aria-hidden className="size-3.5" />
            {expired ? "Expired" : formatCountdown(left)}
          </span>
        </header>
        <div className="grid gap-5 p-5 lg:grid-cols-2">
          <div className="space-y-4">
            {approval.reason && <p className="text-sm">{approval.reason}</p>}
            <ActionFacts action={approval.action} />
            {approval.decision_id > 0 && (
              <Link href={`/decisions/${approval.decision_id}`} className="inline-block text-sm text-brass hover:underline">
                See why the committee wants this (decision #{approval.decision_id})
              </Link>
            )}
          </div>
          {approval.risk && <RiskChecks risk={approval.risk} />}
        </div>
        <footer className="flex flex-wrap gap-2 border-t px-5 py-3.5">
          <Button className="h-10 px-5" disabled={expired || decide.isPending} onClick={() => act(true)}>
            {decide.isPending && decide.variables?.approve ? "Approving…" : "Approve"}
          </Button>
          <Button variant="outline" className="h-10" disabled={expired || decide.isPending} onClick={() => act(false)}>
            Reject
          </Button>
          {expired && <p className="self-center text-sm text-muted-foreground">Expired approvals are final. Ask again in chat if you still want it.</p>}
        </footer>
      </article>
    </motion.li>
  );
}

export function ApprovalsView() {
  const approvals = useApprovals();
  return (
    <>
      <PageHeader title="Approvals" description="Trades above your threshold wait here. Nothing moves until you approve, and anything you ignore expires." />
      <QueryState
        query={approvals}
        label="approvals"
        isEmpty={(a) => a.length === 0}
        empty={
          <EmptyBlock title="Nothing waiting for you" action={<Link href="/limits" className="text-sm text-brass hover:underline">Change the approval threshold</Link>}>
            Trades under your threshold run on their own and show up in Orders.
          </EmptyBlock>
        }
      >
        {(list) => (
          <ul className="space-y-4">
            <AnimatePresence initial={false}>
              {list.map((a) => (
                <ApprovalCard key={a.id} approval={a} />
              ))}
            </AnimatePresence>
          </ul>
        )}
      </QueryState>
    </>
  );
}
