import { CheckCircle2, XCircle } from "lucide-react";
import type { RiskResult } from "@/lib/api/types";
import { humanize } from "@/lib/events";
import { cn } from "@/lib/utils";

export function RiskChecks({ risk, className }: { risk: RiskResult | undefined; className?: string }) {
  if (!risk) return null;
  return (
    <div className={cn("space-y-2", className)}>
      {!risk.passed && risk.reason && (
        <p role="alert" className="rounded-lg border border-bear/40 bg-bear/10 px-3 py-2 text-sm">
          <span className="font-semibold text-bear">Risk gate denied: {humanize(risk.failed_check ?? "check failed")}.</span> {risk.reason}
        </p>
      )}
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
