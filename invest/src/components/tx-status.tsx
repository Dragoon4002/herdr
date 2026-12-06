import { CircleAlert, CircleCheck, Loader2 } from "lucide-react";
import { hashscan } from "@/config/chain";
import { shortHash } from "@/lib/format";
import type { TxState } from "@/lib/tx";
import { ExternalLink } from "./fund-bits";

export function TxStatus({ state, successText, onDismiss }: { state: TxState; successText: string; onDismiss: () => void }) {
  return (
    <div aria-live="polite" className="empty:hidden">
      {state.status === "signing" && (
        <p className="flex items-start gap-2 rounded-lg bg-primary/10 px-3 py-2.5 text-sm">
          <Loader2 className="mt-0.5 size-4 shrink-0 animate-spin text-primary" aria-hidden="true" />
          <span>{state.total > 1 && `Step ${state.step} of ${state.total}: `}confirm <strong className="font-medium">{state.label}</strong> in MetaMask.</span>
        </p>
      )}
      {state.status === "confirming" && (
        <p className="flex flex-wrap items-center gap-2 rounded-lg bg-muted px-3 py-2.5 text-sm">
          <Loader2 className="size-4 shrink-0 animate-spin text-muted-foreground" aria-hidden="true" />
          <span className="flex-1">{state.total > 1 && `Step ${state.step} of ${state.total}: `}{state.label} is confirming on Hedera…</span>
          <ExternalLink href={hashscan.tx(state.hash)} className="font-mono text-xs">{shortHash(state.hash)}</ExternalLink>
        </p>
      )}
      {state.status === "success" && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg bg-bull/10 px-3 py-2.5 text-sm text-bull">
          <CircleCheck className="size-4 shrink-0" aria-hidden="true" />
          <span className="flex-1 font-medium">{successText}</span>
          <ExternalLink href={hashscan.tx(state.hash)} className="text-xs">View on HashScan</ExternalLink>
          <button type="button" onClick={onDismiss} className="rounded px-1.5 text-xs text-muted-foreground hover:text-foreground">Dismiss</button>
        </div>
      )}
      {state.status === "error" && (
        <div role="alert" className="flex flex-wrap items-start gap-2 rounded-lg bg-bear/8 px-3 py-2.5 text-sm text-bear">
          <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{state.message}</span>
          {state.hash && <ExternalLink href={hashscan.tx(state.hash)} className="text-xs">HashScan</ExternalLink>}
          <button type="button" onClick={onDismiss} className="rounded px-1.5 text-xs text-muted-foreground hover:text-foreground">Dismiss</button>
        </div>
      )}
    </div>
  );
}
