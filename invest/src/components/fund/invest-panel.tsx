"use client";

import { useState } from "react";
import Link from "next/link";
import { usdc } from "@/config/chain";
import { usePosition } from "@/hooks/queries";
import { useWallet } from "@/hooks/wallet";
import { formatAmount, formatUsdE8 } from "@/lib/format";
import type { Fund, Position } from "@/lib/reads";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorNote } from "@/components/states";
import { TabSwitcher } from "@/components/tab-switcher";
import { ConnectWalletButton } from "@/components/wallet-button";
import { DepositForm, RedeemForm } from "./invest-forms";
import { EmergencyExit, SettleNow } from "./settle-exit";

const TABS = ["Deposit", "Redeem"] as const;

function Shell({ children }: { children: React.ReactNode }) {
  return (
    <section aria-labelledby="invest" className="space-y-5 rounded-[28px] border border-border bg-secondary/60 p-6">
      <h2 id="invest" className="sr-only">Invest in this fund</h2>
      {children}
    </section>
  );
}

function PositionSummary({ fund, position }: { fund: Fund; position: Position }) {
  const valueE8 = (position.shares * fund.sharePriceUsd) / 10n ** 18n;
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm">
      <div className="flex flex-col-reverse"><dt className="text-muted-foreground">Your shares</dt><dd className="num text-xl font-normal">{formatAmount(position.shares, 18, 2)}</dd></div>
      <div className="flex flex-col-reverse"><dt className="text-muted-foreground">Position value</dt><dd className="num text-xl font-normal">{formatUsdE8(valueE8)}</dd></div>
      <div className="flex flex-col-reverse"><dt className="text-muted-foreground">Pending deposit</dt><dd className="num">{formatAmount(position.pendingDeposit, usdc.decimals, 2)} hUSDC</dd></div>
      <div className="flex flex-col-reverse"><dt className="text-muted-foreground">Pending redemption</dt><dd className="num">{formatAmount(position.pendingRedeem, 18, 2)} shares</dd></div>
    </dl>
  );
}

export const INVITE_ONLY = "This fund is invite-only. Send your wallet address to the manager.";

function InviteOnly({ account }: { account: `0x${string}` }) {
  return (
    <div className="space-y-2 rounded-xl bg-background/40 px-4 py-3 text-sm">
      <p>{INVITE_ONLY}</p>
      <p className="num text-muted-foreground [overflow-wrap:anywhere]">{account}</p>
    </div>
  );
}

function Connected({ fund, position, account }: { fund: Fund; position: Position; account: `0x${string}` }) {
  const [tab, setTab] = useState<(typeof TABS)[number]>("Deposit");
  const holdsAnything = position.shares > 0n || position.pendingDeposit > 0n || position.pendingRedeem > 0n;
  if (!position.investor && !holdsAnything) return <InviteOnly account={account} />;
  return (
    <>
      <TabSwitcher tabs={TABS} active={tab} onChange={setTab} label="Invest action" idPrefix="invest" />
      <PositionSummary fund={fund} position={position} />
      {position.investor && position.usdcBalance === 0n && position.shares === 0n && (
        <p className="rounded-xl bg-background/40 px-4 py-3 text-sm text-muted-foreground">
          No hUSDC in this wallet yet. <Link href="/faucet" className="text-primary hover:underline">Get 10,000 test hUSDC</Link>
        </p>
      )}
      <div id="invest-panel" role="tabpanel" aria-labelledby={`invest-tab-${tab}`}>
        {tab === "Redeem" ? <RedeemForm fund={fund} position={position} /> : position.investor ? <DepositForm fund={fund} position={position} /> : <InviteOnly account={account} />}
      </div>
      <div className="space-y-5 border-t border-border pt-5">
        <SettleNow fund={fund} account={account} />
        <EmergencyExit fund={fund} position={position} />
      </div>
    </>
  );
}

export function InvestPanel({ fund }: { fund: Fund }) {
  const w = useWallet();
  const ready = w.isConnected && !w.wrongNetwork && !!w.address;
  const { data: position, isPending, error, refetch } = usePosition(fund.address, ready ? w.address : undefined);
  if (!ready) {
    return (
      <Shell>
        <p className="text-sm text-muted-foreground">
          {w.isConnected ? "MetaMask is on another network. Switch to Hedera testnet to continue." : "Connect MetaMask to deposit, redeem or exit. Nothing moves until you sign."}
        </p>
        <ConnectWalletButton />
        {w.connectError && <p role="alert" className="text-sm text-bear">{w.connectError.message.split("\n")[0]}</p>}
      </Shell>
    );
  }
  if (error) return <Shell><ErrorNote what="Your position" onRetry={() => refetch()} /></Shell>;
  if (isPending || !position) return <Shell><Skeleton className="h-10 rounded-full" /><Skeleton className="h-20 rounded-xl" /><Skeleton className="h-32 rounded-xl" /></Shell>;
  return <Shell><Connected fund={fund} position={position} account={w.address!} /></Shell>;
}
