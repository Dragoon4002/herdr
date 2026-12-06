"use client";

import Link from "next/link";
import { usdc, USE_MOCKS } from "@/config/chain";
import { usePosition } from "@/hooks/queries";
import { useHasInjectedWallet, useWallet } from "@/hooks/wallet";
import { formatAmount, formatUsdE8 } from "@/lib/format";
import type { Fund, Position } from "@/lib/reads";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ErrorNote } from "@/components/states";
import { DepositForm, RedeemForm } from "./invest-forms";
import { EmergencyExit, SettleNow } from "./settle-exit";

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <section aria-labelledby="invest" className="rounded-2xl border bg-card p-5 shadow-[0_18px_50px_-28px_rgba(10,25,28,0.35)] sm:p-6">
      <h2 id="invest" className="text-lg font-semibold">Invest</h2>
      <div className="mt-4">{children}</div>
    </section>
  );
}

function Gate() {
  const w = useWallet();
  const hasWallet = useHasInjectedWallet() || USE_MOCKS;
  if (!w.isConnected) {
    return (
      <div className="space-y-4">
        <p className="text-sm text-muted-foreground">Connect MetaMask to deposit, redeem or exit. Your funds never leave your control until you sign.</p>
        {hasWallet ? (
          <Button className="h-11 w-full" onClick={w.connect} disabled={w.isConnecting}>{w.isConnecting ? "Check MetaMask…" : "Connect MetaMask"}</Button>
        ) : (
          <Button asChild className="h-11 w-full"><a href="https://metamask.io/download/" target="_blank" rel="noreferrer">Install MetaMask</a></Button>
        )}
        {w.connectError && <p role="alert" className="text-sm text-bear">{w.connectError.message.split("\n")[0]}</p>}
      </div>
    );
  }
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">MetaMask is on another network. Switch to Hedera testnet to continue.</p>
      <Button className="h-11 w-full" onClick={w.switchToHedera} disabled={w.isSwitching}>{w.isSwitching ? "Check MetaMask…" : "Switch to Hedera testnet"}</Button>
    </div>
  );
}

function PositionSummary({ fund, position }: { fund: Fund; position: Position }) {
  const valueE8 = (position.shares * fund.sharePriceUsd) / 10n ** 18n;
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-3 rounded-xl bg-muted/70 p-4 text-sm">
      <div><dt className="text-muted-foreground">Your shares</dt><dd className="num mt-0.5 font-heading text-lg font-semibold">{formatAmount(position.shares, 18, 2)}</dd></div>
      <div><dt className="text-muted-foreground">Value</dt><dd className="num mt-0.5 font-heading text-lg font-semibold">{formatUsdE8(valueE8)}</dd></div>
      <div><dt className="text-muted-foreground">Pending deposit</dt><dd className="num mt-0.5">{formatAmount(position.pendingDeposit, usdc.decimals, 2)} hUSDC</dd></div>
      <div><dt className="text-muted-foreground">Pending redemption</dt><dd className="num mt-0.5">{formatAmount(position.pendingRedeem, 18, 2)} shares</dd></div>
    </dl>
  );
}

export function InvestPanel({ fund }: { fund: Fund }) {
  const w = useWallet();
  const ready = w.isConnected && !w.wrongNetwork && !!w.address;
  const { data: position, isPending, error, refetch } = usePosition(fund.address, ready ? w.address : undefined);
  if (!ready) return <Shell><Gate /></Shell>;
  if (error) return <Shell><ErrorNote what="Your position" onRetry={() => refetch()} /></Shell>;
  if (isPending || !position) return <Shell><Skeleton className="h-28 rounded-xl" /><Skeleton className="mt-4 h-40 rounded-xl" /></Shell>;
  return (
    <Shell>
      <PositionSummary fund={fund} position={position} />
      {position.usdcBalance === 0n && position.shares === 0n && (
        <p className="mt-3 text-sm text-muted-foreground">
          No hUSDC in this wallet. <Link href="/faucet" className="font-medium text-foreground underline underline-offset-4">Get 10,000 test hUSDC</Link>
        </p>
      )}
      <Tabs defaultValue="deposit" className="mt-5">
        <TabsList className="h-10 w-full">
          <TabsTrigger value="deposit">Deposit</TabsTrigger>
          <TabsTrigger value="redeem">Redeem</TabsTrigger>
        </TabsList>
        <TabsContent value="deposit" className="pt-3"><DepositForm fund={fund} position={position} /></TabsContent>
        <TabsContent value="redeem" className="pt-3"><RedeemForm fund={fund} position={position} /></TabsContent>
      </Tabs>
      <div className="mt-6 space-y-5 border-t pt-5">
        <SettleNow fund={fund} account={w.address!} />
        <EmergencyExit fund={fund} position={position} />
      </div>
    </Shell>
  );
}
