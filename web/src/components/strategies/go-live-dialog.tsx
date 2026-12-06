"use client";

import { TriangleAlert } from "lucide-react";
import { useState, type FormEvent, type ReactNode } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";
import { useGoLive } from "@/lib/api/queries";
import type { PaperStats } from "@/lib/api/types";
import { formatUsd } from "@/lib/format";
import { cn } from "@/lib/utils";

export const CONFIRM_PHRASE = "GO LIVE";
const RECOMMENDED_PAPER_DAYS = 7;

function Stats({ stats, name }: { stats: PaperStats; name: string }) {
  const short = stats.days < RECOMMENDED_PAPER_DAYS;
  return (
    <div className="rounded-lg border p-3">
      <p className="text-sm font-medium">{name} in paper</p>
      <dl className="mt-2 grid grid-cols-4 gap-2 text-sm">
        {[
          ["Days", String(stats.days), short],
          ["Trades", String(stats.trades), false],
          ["P&L", formatUsd(stats.pnl), Number(stats.pnl) < 0],
          ["Max DD", `${stats.max_drawdown_pct}%`, false],
        ].map(([k, v, warn]) => (
          <div key={k as string}>
            <dt className="text-xs text-muted-foreground">{k}</dt>
            <dd className={cn("num font-semibold", warn && "text-bear")}>{v}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

interface GoLiveDialogProps {
  trigger: ReactNode;
  stats?: { name: string; stats: PaperStats }[];
}

export function GoLiveDialog({ trigger, stats = [] }: GoLiveDialogProps) {
  const goLive = useGoLive();
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const matches = typed === CONFIRM_PHRASE;

  const toggle = (next: boolean) => {
    setOpen(next);
    setTyped("");
    goLive.reset();
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!matches) return;
    goLive.mutate(typed, {
      onSuccess: () => {
        toast.warning("Live trading is on. Real orders now go to Hedera mainnet.");
        toggle(false);
      },
    });
  };

  return (
    <Dialog open={open} onOpenChange={toggle}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <form onSubmit={submit} className="space-y-5">
          <DialogHeader>
            <DialogTitle className="font-heading text-xl">Switch to live trading</DialogTitle>
            <DialogDescription>Herdr will place real orders on Hedera mainnet with your wallet, within your limits.</DialogDescription>
          </DialogHeader>
          <p role="note" className="flex gap-2 rounded-lg border border-bear/40 bg-bear/10 p-3 text-sm">
            <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0 text-bear" />
            <span>
              <span className="font-semibold">Not recommended — run in paper ≥7 days first.</span> Paper results on live prices are the cheapest
              way to find a bad strategy.
            </span>
          </p>
          {stats.map((s) => (
            <Stats key={s.name} name={s.name} stats={s.stats} />
          ))}
          <div className="space-y-1.5">
            <Label htmlFor="go-live-confirm">
              Type <span className="font-mono font-semibold">{CONFIRM_PHRASE}</span> to confirm
            </Label>
            <Input id="go-live-confirm" autoComplete="off" className="h-10 font-mono" value={typed} onChange={(e) => setTyped(e.target.value)} />
          </div>
          {goLive.isError && (
            <p role="alert" className="text-sm text-bear">
              {errorMessage(goLive.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => toggle(false)}>
              Stay in paper
            </Button>
            <Button type="submit" disabled={!matches || goLive.isPending} className="bg-bear text-[#2a0a0e] hover:bg-bear/90">
              {goLive.isPending ? "Switching…" : "Go live"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
