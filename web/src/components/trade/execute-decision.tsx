"use client";

import { CheckCircle2, Hourglass, ShieldX } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useExecuteDecision } from "@/lib/api/queries";
import type { ProposeResult } from "@/lib/api/types";
import { RiskChecks } from "./risk-checks";

export function ExecuteOutcome({ result }: { result: ProposeResult }) {
  if (result.result === "executed") {
    return (
      <p role="status" className="flex flex-wrap items-center gap-x-2 text-sm text-bull">
        <CheckCircle2 aria-hidden className="size-4" /> Executed. Order {result.order_id} is on the
        <Link href="/orders" className="underline underline-offset-4">
          orders page
        </Link>
      </p>
    );
  }
  if (result.result === "pending_approval") {
    return (
      <p role="status" className="flex flex-wrap items-center gap-x-2 text-sm text-brass">
        <Hourglass aria-hidden className="size-4" /> Held for approval: it is above your threshold.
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

interface ExecuteDecisionProps {
  decisionId: number;
  label?: string;
  allowDismiss?: boolean;
}

export function ExecuteDecision({ decisionId, label = "Execute", allowDismiss = true }: ExecuteDecisionProps) {
  const execute = useExecuteDecision();
  const [dismissed, setDismissed] = useState(false);

  if (execute.data) return <ExecuteOutcome result={execute.data.proposal} />;
  if (dismissed) return <p className="text-sm text-muted-foreground">Skipped. Nothing was sent.</p>;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        <Button className="h-9" disabled={execute.isPending} onClick={() => execute.mutate(decisionId)}>
          {execute.isPending ? "Checking risk…" : label}
        </Button>
        {allowDismiss && (
          <Button variant="outline" className="h-9" disabled={execute.isPending} onClick={() => setDismissed(true)}>
            Skip
          </Button>
        )}
      </div>
      {execute.isError && (
        <p role="alert" className="text-sm text-bear">
          Couldn’t execute: {errorMessage(execute.error)}
        </p>
      )}
    </div>
  );
}
