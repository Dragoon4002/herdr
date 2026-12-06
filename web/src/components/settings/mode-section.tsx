"use client";

import { toast } from "sonner";
import { ModeBadge } from "@/components/herd/signals";
import { SignOutButton } from "@/components/shell/sign-out";
import { GoLiveDialog } from "@/components/strategies/go-live-dialog";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useBackToPaper, useMode } from "@/lib/api/queries";

export function ModeSection() {
  const mode = useMode();
  const back = useBackToPaper();
  const live = mode.data?.current === "live";
  return (
    <div className="flex flex-wrap items-center justify-between gap-4">
      <div className="flex items-center gap-3">
        <ModeBadge mode={mode.data?.current} />
        <p className="text-sm text-muted-foreground">{live ? "Real orders go to Hedera mainnet." : "Virtual money on live mainnet prices."}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        {live ? (
          <Button variant="outline" disabled={back.isPending} onClick={() => back.mutate(undefined, { onSuccess: () => toast.success("Back in paper mode."), onError: (e) => toast.error(errorMessage(e)) })}>
            Back to paper
          </Button>
        ) : (
          <GoLiveDialog
            trigger={
              <Button variant="outline" className="border-bear/50 text-bear">
                Switch to live
              </Button>
            }
          />
        )}
        <SignOutButton />
      </div>
    </div>
  );
}
