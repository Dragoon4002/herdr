"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Download, Loader2, Sparkles } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";
import { CopyButton } from "@/components/herd/copy-button";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { api, errorMessage } from "@/lib/api/client";
import { useGenerateWallet } from "@/lib/api/queries";
import type { Wallet, WalletBackup } from "@/lib/api/types";
import { FieldError } from "./step-frame";

const MIN_FUNDING_HBAR = 10;
const FUNDING_POLL_MS = 3_000;

function downloadBackup(backup: WalletBackup) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(backup, null, 2)], { type: "application/json" }));
  const a = Object.assign(document.createElement("a"), { href: url, download: "herdr-wallet-backup.json" });
  a.click();
  URL.revokeObjectURL(url);
}

function FundPanel({ address, onFunded }: { address: string; onFunded: (w: Wallet) => void }) {
  const wallet = useQuery({
    queryKey: ["wallet", "funding"],
    queryFn: ({ signal }) => api<Wallet>("executor", "/wallet", { signal }),
    refetchInterval: (q) => (q.state.data?.account_id ? false : FUNDING_POLL_MS),
  });
  const funded = wallet.data?.account_id ? wallet.data : null;

  return (
    <div className="grid max-w-2xl gap-5 rounded-xl border p-4 sm:grid-cols-[auto_1fr]">
      <div className="w-fit rounded-lg bg-[#ece7da] p-2.5">
        <QRCodeSVG value={address} size={132} bgColor="#ece7da" fgColor="#0a191c" title={`QR code for ${address}`} />
      </div>
      <div className="min-w-0 space-y-3">
        <p className="text-sm">Send at least {MIN_FUNDING_HBAR} HBAR to this address. Hedera creates the account on the first deposit.</p>
        <div className="flex items-center gap-2">
          <code className="min-w-0 flex-1 truncate rounded-md bg-raised px-2 py-1.5 font-mono text-sm" title={address}>
            {address}
          </code>
          <CopyButton value={address} label="Copy deposit address" />
        </div>
        <p role="status" className="flex items-center gap-2 text-sm">
          {funded ? (
            <>
              <CheckCircle2 aria-hidden className="size-4 text-bull" /> Account {funded.account_id} created
            </>
          ) : (
            <>
              <Loader2 aria-hidden className="size-4 animate-spin text-brass" /> Waiting for funds…
            </>
          )}
        </p>
        {funded ? (
          <Button className="h-9" onClick={() => onFunded(funded)}>
            Continue
          </Button>
        ) : (
          wallet.data && (
            <Button variant="outline" className="h-9" onClick={() => onFunded(wallet.data)}>
              Paper trade without funding
            </Button>
          )
        )}
      </div>
    </div>
  );
}

export function GenerateFlow({ passphrase, onReady }: { passphrase: string; onReady: (w: Wallet) => void }) {
  const generate = useGenerateWallet();
  const [saved, setSaved] = useState(false);
  const [backedUp, setBackedUp] = useState(false);
  const created = generate.data;

  if (!created) {
    return (
      <div className="max-w-xl space-y-3">
        <p className="text-sm text-muted-foreground">Herdr creates a fresh ECDSA key inside the executor. You download an encrypted backup next.</p>
        {generate.isError && <FieldError id="generate-error">{errorMessage(generate.error)}</FieldError>}
        <Button className="h-10" disabled={generate.isPending} onClick={() => generate.mutate({ passphrase })}>
          <Sparkles aria-hidden /> {generate.isPending ? "Generating…" : "Generate a wallet"}
        </Button>
      </div>
    );
  }
  if (!backedUp) {
    return (
      <div className="max-w-xl space-y-4 rounded-xl border p-4">
        <p className="font-medium">Back up your key before funding it</p>
        <p className="text-sm text-muted-foreground">The backup is encrypted with your master passphrase. Without both, nobody can restore this wallet, including you.</p>
        <Button variant="outline" className="h-9" onClick={() => downloadBackup(created.backup)}>
          <Download aria-hidden /> Download encrypted backup
        </Button>
        <div className="flex items-center gap-2.5">
          <Checkbox id="backup-saved" checked={saved} onCheckedChange={(v) => setSaved(v === true)} />
          <Label htmlFor="backup-saved">I saved the backup somewhere safe</Label>
        </div>
        <Button className="h-10" disabled={!saved} onClick={() => setBackedUp(true)}>
          Continue to funding
        </Button>
      </div>
    );
  }
  return <FundPanel address={created.evm_address} onFunded={onReady} />;
}
