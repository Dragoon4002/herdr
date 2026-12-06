"use client";

import { motion } from "motion/react";
import { card } from "@/components/motion/variants";
import { ActionFacts } from "@/components/trade/action-summary";
import { ExecuteDecision } from "@/components/trade/execute-decision";
import type { ChatProposal } from "@/lib/api/types";

export function ProposalCard({ proposal }: { proposal: ChatProposal }) {
  const decisionId = proposal.decision_id ?? proposal.action.decision_id;
  return (
    <motion.article variants={card} initial="initial" animate="enter" aria-label={`Proposed trade: ${proposal.summary}`} className="rounded-2xl border border-brass/40 bg-card">
      <header className="flex items-center justify-between gap-3 border-b px-5 py-3">
        <h3 className="font-heading text-lg font-semibold">{proposal.summary}</h3>
        <span className="rounded-full bg-raised px-2 py-0.5 text-xs text-muted-foreground">Waits for you</span>
      </header>
      <div className="space-y-4 p-5">
        <ActionFacts action={proposal.action} />
        {decisionId ? (
          <ExecuteDecision decisionId={decisionId} label="Execute trade" />
        ) : (
          <p className="text-sm text-muted-foreground">This proposal has no committee decision attached, so it can’t be executed from chat.</p>
        )}
      </div>
    </motion.article>
  );
}
