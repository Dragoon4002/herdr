"use client";

import { Lock } from "lucide-react";
import { CopyButton } from "@/components/herd/copy-button";
import { QueryState } from "@/components/herd/query-state";
import { useWallet } from "@/lib/api/queries";
import { formatQty, walletBalances } from "@/lib/format";
import { cn } from "@/lib/utils";

export function WalletSection() {
  const wallet = useWallet();
  return (
    <QueryState query={wallet} label="wallet">
      {(w) => (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <span className="font-mono text-lg">{w.account_id || "Not activated yet"}</span>
            {w.account_id && <CopyButton value={w.account_id} label="Copy account id" />}
            <span className={cn("flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs", w.locked ? "text-brass" : "text-bull")}>
              <Lock aria-hidden className="size-3" /> {w.locked ? "Locked" : "Unlocked"}
            </span>
          </div>
          <p className="font-mono text-xs break-all text-muted-foreground">{w.evm_address}</p>
          <ul aria-label="Balances" className="flex flex-wrap gap-2">
            {walletBalances(w).map((b) => (
              <li key={b.asset} className="rounded-lg bg-raised px-3 py-2 text-sm">
                <span className="num font-semibold">{formatQty(b.amount, b.decimals)}</span> {b.asset}
              </li>
            ))}
          </ul>
          <p className="text-sm text-muted-foreground">The key stays encrypted with your master passphrase. Herdr never exports it from the dashboard.</p>
        </div>
      )}
    </QueryState>
  );
}
