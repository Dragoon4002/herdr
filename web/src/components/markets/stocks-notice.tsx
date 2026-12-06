"use client";

import { useState } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { useStored } from "@/hooks/use-stored";
import { PREF } from "@/lib/prefs";

export const MARKET_CLOSED_TEXT = "US stock market closed — tokenized stocks trade Mon 02:00 – Sat 02:00 Berlin";

export function useStocksNotice() {
  const [ackAt, setAckAt] = useStored<string | null>(PREF.stocksNoticeAck, null);
  const [pending, setPending] = useState<(() => void) | null>(null);

  const guard = (action: () => void) => {
    if (ackAt) action();
    else setPending(() => action);
  };

  const dialog = (
    <AlertDialog open={pending !== null} onOpenChange={(o) => !o && setPending(null)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Before you add stocks</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="space-y-2">
              <p>
                Stocks on Herdr are Robinhood tokenized securities traded through SODAX on Hedera. They are debt instruments that track the
                share price. They carry no shareholder rights.
              </p>
              <p>SODAX restricts US persons. You are responsible for your own eligibility. We show this once.</p>
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Not now</AlertDialogCancel>
          <AlertDialogAction
            onClick={() => {
              setAckAt(new Date().toISOString());
              pending?.();
              setPending(null);
            }}
          >
            I understand, add stocks
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );

  return { acknowledged: !!ackAt, guard, dialog };
}
