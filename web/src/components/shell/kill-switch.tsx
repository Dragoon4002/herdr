"use client";

import { Octagon, Play } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useMode, usePause, useResume } from "@/lib/api/queries";

export function KillSwitch() {
  const mode = useMode();
  const pause = usePause();
  const resume = useResume();
  const [open, setOpen] = useState(false);
  const confirmPause = async () => {
    try {
      const res = await pause.mutateAsync();
      setOpen(false);
      toast.success(`Trading paused. ${(res as { cancelled?: number }).cancelled ?? 0} open orders cancelled.`);
    } catch (err) {
      toast.error(`Couldn’t pause: ${errorMessage(err)}`);
    }
  };

  if (mode.data?.paused) {
    return (
      <Button
        variant="outline"
        className="h-9 border-bull/50 text-bull"
        disabled={resume.isPending}
        onClick={() => resume.mutate(undefined, { onSuccess: () => toast.success("Trading resumed."), onError: (e) => toast.error(errorMessage(e)) })}
      >
        <Play aria-hidden /> Resume trading
      </Button>
    );
  }

  return (
    <AlertDialog open={open} onOpenChange={setOpen}>
      <AlertDialogTrigger asChild>
        <Button variant="outline" className="h-9 border-bear/60 bg-bear/10 font-semibold text-bear hover:bg-bear/20 hover:text-bear">
          <Octagon aria-hidden /> Pause all
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Pause all trading?</AlertDialogTitle>
          <AlertDialogDescription>
            Herdr cancels every open order and intent, and the risk gate denies new trades until you resume. Monitors keep watching but
            nothing executes.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Keep trading</AlertDialogCancel>
          <AlertDialogAction
            className="bg-bear text-[#2a0a0e] hover:bg-bear/90"
            disabled={pause.isPending}
            onClick={(e) => {
              e.preventDefault();
              confirmPause();
            }}
          >
            {pause.isPending ? "Pausing…" : "Pause and cancel orders"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
