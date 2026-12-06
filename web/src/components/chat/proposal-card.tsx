"use client";

import { CheckCircle2, Hourglass, ShieldX } from "lucide-react";
import { motion } from "motion/react";
import Link from "next/link";
import { useState } from "react";
import { card } from "@/components/motion/variants";
import { ActionFacts } from "@/components/trade/action-summary";
import { RiskChecks } from "@/components/trade/risk-checks";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { usePropose } from "@/lib/api/queries";
import type { ChatProposal, ProposeResult } from "@/lib/api/types";

function Outcome({ result }: { result: ProposeResult }) {
  if (result.result === "executed") {
    return (
      <p role="status" className="flex items-center gap-2 text-sm text-bull">
        <CheckCircle2 aria-hidden className="size-4" /> Executed. Order {result.order_id} is on the{" "}
        <Link href="/orders" className="underline underline-offset-4">
          orders page
        </Link>
        .
      </p>
    );
  }
  if (result.result === "pending_approval") {
    return (
      <p role="status" className="flex items-center gap-2 text-sm text-brass">
        <Hourglass aria-hidden className="size-4" /> Held for approval: it is above your threshold.{" "}
        <Link href="/approvals" className="underline underline-offset-4">
          Review it
        </Link>
      </p>
    );
  }
  return (
    <div className="space-y-2">
      <p className="flex items-center gap-2 text-sm font-semibold text-bear">
        <ShieldX aria-hidden className="size-4" /> Not executed
      </p>
      <RiskChecks risk={result.risk} />
    </div>
  );
}

export function ProposalCard({ proposal }: { proposal: ChatProposal }) {
  const propose = usePropose();
  const [rejected, setRejected] = useState(false);
  const decided = propose.data || rejected;

  return (
    <motion.article variants={card} initial="initial" animate="enter" aria-label={`Proposed trade: ${proposal.summary}`} className="rounded-2xl border border-brass/40 bg-card">
      <header className="flex items-center justify-between gap-3 border-b px-5 py-3">
        <h3 className="font-heading text-lg font-semibold">{proposal.summary}</h3>
        <span className="rounded-full bg-raised px-2 py-0.5 text-xs text-muted-foreground">Needs your go-ahead</span>
      </header>
      <div className="space-y-4 p-5">
        <ActionFacts action={proposal.action} />
        {propose.data && <Outcome result={propose.data} />}
        {rejected && <p className="text-sm text-muted-foreground">Rejected. Nothing was sent.</p>}
        {propose.isError && (
          <p role="alert" className="text-sm text-bear">
            Couldn’t submit: {errorMessage(propose.error)}
          </p>
        )}
        {!decided && (
          <div className="flex flex-wrap gap-2">
            <Button className="h-9" disabled={propose.isPending} onClick={() => propose.mutate(proposal.action)}>
              {propose.isPending ? "Checking risk…" : "Approve and send"}
            </Button>
            <Button variant="outline" className="h-9" disabled={propose.isPending} onClick={() => setRejected(true)}>
              Reject
            </Button>
          </div>
        )}
      </div>
    </motion.article>
  );
}
