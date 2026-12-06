"use client";

import { CheckCircle2 } from "lucide-react";
import { useState } from "react";
import { AssetMark } from "@/components/herd/signals";
import { QueryState } from "@/components/herd/query-state";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { errorMessage } from "@/lib/api/client";
import { useAssociateTokens, useTokens } from "@/lib/api/queries";
import { FieldError, StepFrame } from "./step-frame";

const ASSOCIATION_FEE_USD = 0.05;
const PRESELECTED = new Set(["USDC", "SAUCE", "NVDA"]);

export function AssociateStep({ onDone }: { onDone: () => void }) {
  const tokens = useTokens();
  const associate = useAssociateTokens();
  const [picked, setPicked] = useState<Set<string>>(PRESELECTED);

  const toggle = (symbol: string) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(symbol)) next.delete(symbol);
      else next.add(symbol);
      return next;
    });

  return (
    <StepFrame
      title="Choose what this account can hold"
      description="Hedera accounts must opt in to each token before receiving it. Each association costs about $0.05, paid once, in one batch."
      footer={
        associate.isSuccess ? (
          <Button className="h-10 px-5" onClick={onDone}>
            Continue
          </Button>
        ) : (
          <>
            <Button className="h-10 px-5" disabled={!picked.size || associate.isPending} onClick={() => associate.mutate([...picked])}>
              {associate.isPending ? "Associating…" : `Associate ${picked.size} tokens for ~$${(picked.size * ASSOCIATION_FEE_USD).toFixed(2)}`}
            </Button>
            <Button variant="ghost" className="h-10" onClick={onDone}>
              Skip for now
            </Button>
          </>
        )
      }
    >
      <QueryState query={tokens} label="Hedera tokens">
        {(list) => (
          <fieldset>
            <legend className="sr-only">Tokens to associate</legend>
            <ul className="grid max-w-3xl gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {list
                .filter((t) => t.kind !== "native")
                .map((t) => (
                  <li key={t.symbol}>
                    <label className="flex cursor-pointer items-center gap-3 rounded-lg border px-3 py-2.5 transition-colors hover:border-foreground/30 has-[[data-state=checked]]:border-brass">
                      <Checkbox checked={picked.has(t.symbol)} onCheckedChange={() => toggle(t.symbol)} disabled={associate.isSuccess} />
                      <AssetMark symbol={t.symbol} kind={t.kind} size="sm" />
                      <span className="min-w-0">
                        <span className="block text-sm font-medium">{t.symbol}</span>
                        <span className="block truncate text-xs text-muted-foreground">{t.name}</span>
                      </span>
                    </label>
                  </li>
                ))}
            </ul>
          </fieldset>
        )}
      </QueryState>
      {associate.isError && <FieldError id="associate-error">{errorMessage(associate.error)}</FieldError>}
      {associate.isSuccess && (
        <p role="status" className="flex items-center gap-2 text-sm text-bull">
          <CheckCircle2 aria-hidden className="size-4" /> Associated {associate.data.associated.length} tokens in transaction {associate.data.tx_id}
        </p>
      )}
    </StepFrame>
  );
}
