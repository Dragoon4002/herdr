"use client";

import Link from "next/link";
import { ModeBadge } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { StepFrame } from "./step-frame";

const PAPER_BALANCE = "$10,000";
const FIRST_ACTIONS = [
  { title: "Ask about an asset", body: "“How does NVDA look?” runs the full committee." },
  { title: "Create a monitor", body: "“Tell me if HBAR drops below 0.27 and buy $20.”" },
  { title: "Backtest a strategy", body: "Describe it in plain English and see the report." },
];

export function FinishStep({ ownAgent, onFinish }: { ownAgent: boolean; onFinish: () => void }) {
  return (
    <StepFrame
      title="Herdr is ready"
      description={
        <span className="flex flex-wrap items-center gap-2">
          You start in <ModeBadge mode="paper" /> with {PAPER_BALANCE} of virtual money on live mainnet prices.
        </span>
      }
      footer={
        <Button asChild className="h-11 px-6 text-base" onClick={onFinish}>
          <Link href="/">Open the advisor</Link>
        </Button>
      }
    >
      <p className="max-w-[60ch]">
        Live trading isn’t offered here on purpose. Run in paper for a week, then switch in Settings with a typed confirmation.
        {ownAgent && " Your own agent can connect from Settings, under Connected agents."}
      </p>
      <ul className="grid max-w-3xl gap-3 sm:grid-cols-3">
        {FIRST_ACTIONS.map((a) => (
          <li key={a.title} className="rounded-xl border bg-card p-4">
            <p className="font-medium">{a.title}</p>
            <p className="mt-1 text-sm text-muted-foreground">{a.body}</p>
          </li>
        ))}
      </ul>
    </StepFrame>
  );
}
