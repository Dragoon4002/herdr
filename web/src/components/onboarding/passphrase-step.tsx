"use client";

import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { useSetupPassphrase } from "@/lib/api/queries";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { FieldError, StepFrame } from "./step-frame";

export const MIN_PASSPHRASE = 12;

export function passphraseProblem(value: string, confirm: string): string | null {
  if (value.length < MIN_PASSPHRASE) return `Use at least ${MIN_PASSPHRASE} characters. A short sentence works well.`;
  if (value !== confirm) return "The two passphrases don’t match.";
  return null;
}

interface Props {
  onDone: (passphrase: string, autoUnlock: boolean) => void;
}

export function PassphraseStep({ onDone }: Props) {
  const [value, setValue] = useState("");
  const [confirm, setConfirm] = useState("");
  const [autoUnlock, setAutoUnlock] = useState(false);
  const [touched, setTouched] = useState(false);
  const setup = useSetupPassphrase();
  const problem = passphraseProblem(value, confirm);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    if (!problem) setup.mutate(value, { onSuccess: () => onDone(value, autoUnlock) });
  };

  return (
    <form onSubmit={submit} noValidate className="h-full">
      <StepFrame
        title="Secure this instance"
        description="One master passphrase signs you in to the dashboard and encrypts the wallet key. Herdr can’t recover it, so store it in your password manager."
        footer={
          <>
            <Button type="submit" className="h-10 px-5" disabled={setup.isPending}>
              {setup.isPending ? "Saving…" : "Continue"}
            </Button>
            {setup.isError && <FieldError id="setup-error">{errorMessage(setup.error)}</FieldError>}
          </>
        }
      >
        <div className="max-w-md space-y-1.5">
          <Label htmlFor="passphrase">Master passphrase</Label>
          <Input
            id="passphrase"
            type="password"
            autoComplete="new-password"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            aria-describedby="passphrase-hint"
            className="h-10"
          />
          <p id="passphrase-hint" className="text-sm text-muted-foreground">
            {value.length}/{MIN_PASSPHRASE} characters minimum
          </p>
        </div>
        <div className="max-w-md space-y-1.5">
          <Label htmlFor="passphrase-confirm">Type it again</Label>
          <Input
            id="passphrase-confirm"
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            aria-invalid={touched && !!problem}
            aria-describedby={touched && problem ? "passphrase-error" : undefined}
            className="h-10"
          />
          {touched && problem && <FieldError id="passphrase-error">{problem}</FieldError>}
        </div>
        <div className="flex max-w-md items-start gap-3 rounded-xl border p-4">
          <Switch id="auto-unlock" checked={autoUnlock} onCheckedChange={setAutoUnlock} className="mt-0.5" />
          <div>
            <Label htmlFor="auto-unlock">Unlock automatically after restarts</Label>
            <p className="mt-1 text-sm text-muted-foreground">
              For unattended servers. Anyone with access to the machine can then trade with your key. Off by default.
            </p>
          </div>
        </div>
      </StepFrame>
    </form>
  );
}
