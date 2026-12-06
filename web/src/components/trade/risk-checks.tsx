import { CheckCircle2, XCircle } from "lucide-react";
import type { RiskResult } from "@/lib/api/types";
import { humanize } from "@/lib/events";
import { cn } from "@/lib/utils";

// SODAX quotes carry a fixed solver fee (~$0.52 measured), which dwarfs small stock trades.
export const SMALL_TRADE_HINT =
  "Stock swaps on SODAX pay a fixed fee of about $0.50, so trades under about $10 fail the slippage check. Try $10 or more.";

export function RiskChecks({ risk, className }: { risk: RiskResult | undefined; className?: string }) {
  if (!risk) return null;
  return (
    <div className={cn("space-y-2", className)}>
      {!risk.passed && risk.reason && (
        <p role="alert" className="rounded-lg border border-bear/40 bg-bear/10 px-3 py-2 text-sm">
          <span className="font-semibold text-bear">Risk gate denied: {humanize(risk.failed_check ?? "check failed")}.</span> {risk.reason}
        </p>
      )}
      {risk.failed_check === "slippage" && <p className="text-sm text-muted-foreground">{SMALL_TRADE_HINT}</p>}
      <ul aria-label="Risk checks" className="divide-y rounded-lg border">
        {(risk.checks ?? []).map((c) => (
          <li key={c.name} className="flex items-center gap-2.5 px-3 py-2 text-sm">
            {c.passed ? (
              <CheckCircle2 aria-label="passed" className="size-4 shrink-0 text-bull" />
            ) : (
              <XCircle aria-label="failed" className="size-4 shrink-0 text-bear" />
            )}
            <span className="flex-1 capitalize">{humanize(c.name)}</span>
            {c.detail && <span className="num text-right text-muted-foreground">{c.detail}</span>}
          </li>
        ))}
      </ul>
    </div>
  );
}
