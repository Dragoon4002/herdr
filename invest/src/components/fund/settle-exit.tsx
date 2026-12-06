"use client";

import { useState } from "react";
import { Clock, DoorOpen } from "lucide-react";
import type { Address } from "viem";
import { useSettleCheck } from "@/hooks/queries";
import { useTxFlow } from "@/hooks/wallet";
import { vaultAbi } from "@/lib/abi";
import { formatAmount, formatUsd, usdFromE8 } from "@/lib/format";
import type { Fund, Position } from "@/lib/reads";
import { humanizeError, isBusy, STALE_PRICE_MESSAGE } from "@/lib/tx";
import { simulateAndWrite } from "@/lib/writes";
import { Button } from "@/components/ui/button";
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle, AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { TxStatus } from "@/components/tx-status";

export function SettleNow({ fund, account }: { fund: Fund; account: Address }) {
  const check = useSettleCheck(fund.address, account);
  const tx = useTxFlow();
  const nothingPending = fund.pending.depositUsdc === 0n && fund.pending.redeemShares === 0n;
  const blocked = check.data && !check.data.ok ? check.data : undefined;
  const disabled = isBusy(tx.state) || nothingPending || check.isPending || !!blocked;
  return (
    <div className="space-y-3">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="font-medium">Settle now</h3>
          <p className="text-sm text-muted-foreground">Processes all pending requests at the current NAV. Anyone can trigger it.</p>
        </div>
        <Button
          variant="outline"
          className="h-9 shrink-0"
          disabled={disabled}
          onClick={() => tx.run([{ label: "Settle", send: () => simulateAndWrite(fund.address, vaultAbi, "settle") }])}
        >
          {check.isPending ? "Checking…" : "Settle"}
        </Button>
      </div>
      {nothingPending ? (
        <p className="text-sm text-muted-foreground">Nothing is waiting to settle.</p>
      ) : blocked && (
        <p className="flex gap-2 rounded-lg bg-primary/10 px-3 py-2.5 text-sm text-primary">
          <Clock className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          {blocked.stale ? STALE_PRICE_MESSAGE : humanizeError(blocked.error)}
        </p>
      )}
      <TxStatus state={tx.state} successText="Settled. Pending deposits and redemptions are processed." onDismiss={tx.reset} />
    </div>
  );
}

export function EmergencyExit({ fund, position }: { fund: Fund; position: Position }) {
  const tx = useTxFlow();
  const [open, setOpen] = useState(false);
  const shares = position.shares;
  const payout = fund.totalSupply === 0n ? [] : fund.holdings.filter((h) => h.balance > 0n).map((h) => ({ ...h, out: (h.balance * shares) / fund.totalSupply }));
  const valueUsd = fund.totalSupply === 0n ? 0 : usdFromE8((fund.navUsd * shares) / fund.totalSupply);
  return (
    <div className="space-y-3">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="font-medium">Emergency exit</h3>
          <p className="text-sm text-muted-foreground">Leave right now with your share of every token the fund holds. No prices needed; works even when paused.</p>
        </div>
        <AlertDialog open={open} onOpenChange={setOpen}>
          <AlertDialogTrigger asChild>
            <Button variant="destructive" className="h-9 shrink-0" disabled={shares === 0n || isBusy(tx.state)}>
              <DoorOpen aria-hidden="true" /> Exit
            </Button>
          </AlertDialogTrigger>
          <AlertDialogContent className="data-[size=default]:max-w-md data-[size=default]:sm:max-w-md">
            <AlertDialogHeader>
              <AlertDialogTitle className="text-lg">Exit {fund.name}?</AlertDialogTitle>
              <AlertDialogDescription>
                All {formatAmount(shares, 18)} of your shares are burned and you receive these tokens directly. This can&apos;t be undone.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <ul className="num divide-y rounded-lg border text-sm">
              {payout.map((p) => (
                <li key={p.address} className="flex justify-between gap-3 px-3 py-2">
                  <span className="font-medium">{p.symbol}</span>
                  <span>{formatAmount(p.out, p.decimals)}</span>
                </li>
              ))}
              <li className="flex justify-between gap-3 bg-muted/60 px-3 py-2 text-muted-foreground">
                <span>Approximate value</span><span>{formatUsd(valueUsd)}</span>
              </li>
            </ul>
            <AlertDialogFooter>
              <AlertDialogCancel>Keep my shares</AlertDialogCancel>
              <AlertDialogAction
                variant="destructive"
                onClick={() => tx.run([{ label: "Emergency exit", send: () => simulateAndWrite(fund.address, vaultAbi, "emergencyExit", [shares]) }])}
              >
                Exit and receive tokens
              </AlertDialogAction>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      </div>
      {shares === 0n && <p className="text-sm text-muted-foreground">You hold no shares in this fund.</p>}
      <TxStatus state={tx.state} successText="Exited. The tokens are in your wallet." onDismiss={tx.reset} />
    </div>
  );
}
