"use client";

import { Lock } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api/client";
import { useUnlockWallet, useWallet } from "@/lib/api/queries";
import { Logo } from "./nav";

const NOT_CONFIGURED = 404;

function UnlockScreen() {
  const unlock = useUnlockWallet();
  const [passphrase, setPassphrase] = useState("");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    unlock.mutate(passphrase);
  };

  return (
    <main className="contour grid min-h-dvh place-items-center p-6">
      <form onSubmit={submit} className="w-full max-w-sm space-y-5 rounded-2xl border bg-card p-6">
        <Logo />
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-semibold">
            <Lock aria-hidden className="size-5 text-brass" /> Herdr is locked
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">Enter your master passphrase to unlock the wallet and resume the agent.</p>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="unlock-passphrase">Master passphrase</Label>
          <Input
            id="unlock-passphrase"
            type="password"
            autoComplete="current-password"
            value={passphrase}
            onChange={(e) => setPassphrase(e.target.value)}
            aria-invalid={unlock.isError}
            aria-describedby={unlock.isError ? "unlock-error" : undefined}
            required
          />
          {unlock.isError && (
            <p id="unlock-error" role="alert" className="text-sm text-bear">
              {errorMessage(unlock.error)}
            </p>
          )}
        </div>
        <Button type="submit" className="h-10 w-full" disabled={unlock.isPending || !passphrase}>
          {unlock.isPending ? "Unlocking…" : "Unlock"}
        </Button>
      </form>
    </main>
  );
}

export function WalletGate({ children }: { children: ReactNode }) {
  const wallet = useWallet();
  const router = useRouter();
  const notConfigured = wallet.error instanceof ApiError && wallet.error.status === NOT_CONFIGURED;

  useEffect(() => {
    if (notConfigured) router.replace("/setup");
  }, [notConfigured, router]);

  if (wallet.isPending || notConfigured) {
    return (
      <div role="status" aria-label="Loading Herdr" className="grid min-h-dvh place-items-center">
        <Logo className="animate-pulse" />
      </div>
    );
  }
  if (wallet.data?.locked) return <UnlockScreen />;
  return <>{children}</>;
}
