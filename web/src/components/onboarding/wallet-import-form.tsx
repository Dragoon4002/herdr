"use client";

import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";
import { useImportWallet } from "@/lib/api/queries";
import type { Wallet } from "@/lib/api/types";
import { FieldError } from "./step-frame";

export function ImportForm({ passphrase, onImported }: { passphrase: string; onImported: (w: Wallet) => void }) {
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
