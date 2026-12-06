"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Download, KeyRound, Loader2, Sparkles } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { useState, type FormEvent } from "react";
import { CopyButton } from "@/components/herd/copy-button";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api, errorMessage } from "@/lib/api/client";
import { useGenerateWallet, useImportWallet } from "@/lib/api/queries";
import type { Wallet } from "@/lib/api/types";
import { formatQty } from "@/lib/format";
import { FieldError, StepFrame } from "./step-frame";

const MIN_FUNDING_HBAR = 10;
const FUNDING_POLL_MS = 3_000;

function Balances({ wallet }: { wallet: Wallet }) {
  return (
    <div className="max-w-xl rounded-xl border border-bull/40 bg-bull/5 p-4">
      <p className="flex items-center gap-2 font-medium text-bull">
        <CheckCircle2 aria-hidden className="size-4" /> Account {wallet.account_id} is ready
      </p>
      <ul className="mt-2 flex flex-wrap gap-x-6 gap-y-1 text-sm">
        {wallet.balances.map((b) => (
          <li key={b.asset} className="num">
            {formatQty(b.amount, b.decimals)} {b.asset}
          </li>
        ))}
      </ul>
    </div>
  );
}

function ImportForm({ passphrase, onImported }: { passphrase: string; onImported: (w: Wallet) => void }) {
  const importWallet = useImportWallet();
  const [key, setKey] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    importWallet.mutate({ private_key: key.trim(), passphrase }, { onSuccess: onImported });
  };
  return (
    <form onSubmit={submit} className="max-w-xl space-y-3">
      <div className="space-y-1.5">
        <Label htmlFor="private-key">ECDSA private key</Label>
        <Input
          id="private-key"
          type="password"
          autoComplete="off"
          spellCheck={false}
          placeholder="0x followed by 64 hex characters"
          className="h-10 font-mono"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          aria-invalid={importWallet.isError}
          aria-describedby="private-key-hint"
          required
        />
        <p id="private-key-hint" className="text-sm text-muted-foreground">
          Encrypted with your passphrase and kept only by the executor. It never reaches this browser again.
        </p>
      </div>
      {importWallet.isError && <FieldError id="import-error">{errorMessage(importWallet.error)}</FieldError>}
      <Button type="submit" className="h-10" disabled={importWallet.isPending || !key}>
        {importWallet.isPending ? "Looking up the account…" : "Import key"}
      </Button>
    </form>
  );
}

function downloadBackup(backup: string) {
  const url = URL.createObjectURL(new Blob([backup], { type: "text/plain" }));
  const a = Object.assign(document.createElement("a"), { href: url, download: "herdr-wallet-backup.txt" });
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
        {funded && (
          <Button className="h-9" onClick={() => onFunded(funded)}>
            Continue
          </Button>
        )}
      </div>
    </div>
  );
}

function GenerateFlow({ passphrase, onReady }: { passphrase: string; onReady: (w: Wallet) => void }) {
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

export function WalletStep({ passphrase, onDone }: { passphrase: string; onDone: () => void }) {
  const [wallet, setWallet] = useState<Wallet | null>(null);
  return (
    <StepFrame
      title="Add a wallet"
      description="Herdr trades from one Hedera account. Bring an existing key or let Herdr make one. Everything starts in paper mode either way."
      footer={
        <Button className="h-10 px-5" disabled={!wallet} onClick={onDone}>
          Continue
        </Button>
      }
    >
      {wallet ? (
        <Balances wallet={wallet} />
      ) : (
        <Tabs defaultValue="generate" className="max-w-2xl">
          <TabsList className="h-10">
            <TabsTrigger value="generate" className="px-3">
              <Sparkles aria-hidden /> Generate new
            </TabsTrigger>
            <TabsTrigger value="import" className="px-3">
              <KeyRound aria-hidden /> Import key
            </TabsTrigger>
          </TabsList>
          <TabsContent value="generate" className="pt-4">
            <GenerateFlow passphrase={passphrase} onReady={setWallet} />
          </TabsContent>
          <TabsContent value="import" className="pt-4">
            <ImportForm passphrase={passphrase} onImported={setWallet} />
          </TabsContent>
        </Tabs>
      )}
    </StepFrame>
  );
}
