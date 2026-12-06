"use client";

import { useState, type FormEvent } from "react";
import type { Address } from "viem";
import { usdc } from "@/config/chain";
import { useTxFlow, type TxStep } from "@/hooks/wallet";
import { erc20Abi, vaultAbi } from "@/lib/abi";
import { formatAmount, formatUsdE8 } from "@/lib/format";
import type { Fund, Position } from "@/lib/reads";
import { isBusy } from "@/lib/tx";
import { simulateAndWrite } from "@/lib/writes";
import { Button } from "@/components/ui/button";
import { TxStatus } from "@/components/tx-status";
import { AmountField, checkAmount } from "./amount-field";

const PRIMARY = "h-auto w-full rounded-2xl py-4 text-lg font-medium";

export function DepositForm({ fund, position }: { fund: Fund; position: Position }) {
  const [input, setInput] = useState("");
  const tx = useTxFlow();
  const { value, error } = checkAmount(input, usdc.decimals, position.usdcBalance, "That's more hUSDC than your wallet holds. Get more from the faucet.");
  const needsApproval = value > position.allowance;
  const busy = isBusy(tx.state);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (error || value === 0n) return;
    const steps: TxStep[] = [];
    if (needsApproval) steps.push({ label: "Approve hUSDC", send: () => simulateAndWrite(usdc.address, erc20Abi, "approve", [fund.address, value]) });
    steps.push({ label: "Request deposit", send: () => simulateAndWrite(fund.address, vaultAbi, "requestDeposit", [value]) });
    await tx.run(steps);
    setInput("");
  }

  if (fund.paused) return <p className="rounded-lg bg-muted px-3 py-3 text-sm text-muted-foreground">Deposits are closed while the manager has the fund paused.</p>;
  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <AmountField label="You're depositing" unit="hUSDC" value={input} onChange={setInput} max={position.usdcBalance} decimals={usdc.decimals} error={error} disabled={busy} hint={`≈ ${formatUsdE8(value * 100n)}`} />
      {value > 0n && !error && (
        <ol className="space-y-1 text-sm text-muted-foreground">
          {needsApproval && <li>1. Approve the vault to take {formatAmount(value, usdc.decimals)} hUSDC</li>}
          <li>{needsApproval ? "2." : "1."} Queue the deposit; shares mint at the next settlement</li>
        </ol>
      )}
      <Button type="submit" className={PRIMARY} disabled={busy || !!error || value === 0n}>
        {busy ? "Working…" : needsApproval && value > 0n ? "Approve and deposit" : "Request deposit"}
      </Button>
      <TxStatus state={tx.state} successText="Deposit queued. Shares arrive at the next settlement." onDismiss={tx.reset} />
      {position.pendingDeposit > 0n && <CancelDeposit vault={fund.address} amount={position.pendingDeposit} />}
    </form>
  );
}

function CancelDeposit({ vault, amount }: { vault: Address; amount: bigint }) {
  const tx = useTxFlow();
  return (
    <div className="space-y-2 border-t pt-3 text-sm">
      <p className="flex flex-wrap items-center justify-between gap-2">
        <span className="num text-muted-foreground">{formatAmount(amount, usdc.decimals)} hUSDC waiting to settle</span>
        <Button type="button" variant="outline" size="sm" disabled={isBusy(tx.state)} onClick={() => tx.run([{ label: "Cancel deposit", send: () => simulateAndWrite(vault, vaultAbi, "cancelDeposit") }])}>
          Cancel pending deposit
        </Button>
      </p>
      <TxStatus state={tx.state} successText="Deposit cancelled and hUSDC returned." onDismiss={tx.reset} />
    </div>
  );
}

export function RedeemForm({ fund, position }: { fund: Fund; position: Position }) {
  const [input, setInput] = useState("");
  const tx = useTxFlow();
  const { value, error } = checkAmount(input, 18, position.shares, "You don't hold that many shares.");
  const busy = isBusy(tx.state);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (error || value === 0n) return;
    await tx.run([{ label: "Request redemption", send: () => simulateAndWrite(fund.address, vaultAbi, "requestRedeem", [value]) }]);
    setInput("");
  }

  return (
    <form onSubmit={submit} className="space-y-4" noValidate>
      <AmountField label="You're redeeming" unit={fund.symbol} value={input} onChange={setInput} max={position.shares} decimals={18} error={error} disabled={busy} hint={`≈ ${formatUsdE8((value * fund.sharePriceUsd) / 10n ** 18n)} at the current share price`} icon={<span aria-hidden="true" className="size-5 rounded-full bg-gradient-to-r from-indigo-400 to-purple-500" />} />
      <p className="text-sm text-muted-foreground">Your shares are held in escrow and paid out in hUSDC at the next settlement&apos;s NAV.</p>
      <Button type="submit" className={PRIMARY} disabled={busy || !!error || value === 0n}>
        {busy ? "Working…" : "Request redemption"}
      </Button>
      <TxStatus state={tx.state} successText="Redemption queued. hUSDC arrives at the next settlement." onDismiss={tx.reset} />
    </form>
  );
}
