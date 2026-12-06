"use client";

import { useEffect, useState } from "react";
import { Coins, Plus } from "lucide-react";
import { watchAsset } from "wagmi/actions";
import { deployments, isDeployed, usdc, USE_MOCKS } from "@/config/chain";
import { useNextDripAt, useUsdcBalance } from "@/hooks/queries";
import { useHasInjectedWallet, useTxFlow, useWallet } from "@/hooks/wallet";
import { faucetAbi } from "@/lib/abi";
import { formatAmount, formatCountdown } from "@/lib/format";
import { humanizeError, isBusy } from "@/lib/tx";
import { wagmiConfig } from "@/lib/wagmi";
import { simulateAndWrite } from "@/lib/writes";
import { Button } from "@/components/ui/button";
import { TxStatus } from "@/components/tx-status";

function useNow() {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return now;
}

function AddToken() {
  const [note, setNote] = useState<string>();
  async function add() {
    try {
      const added = await watchAsset(wagmiConfig, { type: "ERC20", options: { address: usdc.address, symbol: usdc.symbol, decimals: usdc.decimals } });
      setNote(added ? "hUSDC added to MetaMask." : "MetaMask didn't add the token.");
    } catch (e) {
      setNote(humanizeError(e));
    }
  }
  return (
    <div className="flex flex-wrap items-center gap-3">
      <Button variant="outline" className="h-10" onClick={add}><Plus aria-hidden="true" /> Add hUSDC to MetaMask</Button>
      <span role="status" className="text-sm text-muted-foreground">{note}</span>
    </div>
  );
}

function Claim({ address }: { address: `0x${string}` }) {
  const now = useNow();
  const tx = useTxFlow();
  const balance = useUsdcBalance(address);
  const next = useNextDripAt(address);
  const wait = (next.data ?? 0) - now / 1000;
  const locked = wait > 0;
  return (
    <div className="space-y-5">
      <dl className="grid grid-cols-2 gap-4 rounded-xl bg-muted/70 p-4">
        <div><dt className="text-sm text-muted-foreground">Your hUSDC</dt><dd className="num mt-0.5 font-heading text-2xl font-semibold">{balance.data === undefined ? "…" : formatAmount(balance.data, usdc.decimals, 2)}</dd></div>
        <div><dt className="text-sm text-muted-foreground">Next claim</dt><dd className="num mt-0.5 font-heading text-2xl font-semibold">{next.isPending ? "…" : locked ? formatCountdown(wait) : "Ready"}</dd></div>
      </dl>
      <Button className="h-12 w-full text-base" disabled={locked || isBusy(tx.state) || !isDeployed} onClick={() => tx.run([{ label: "Claim hUSDC", send: () => simulateAndWrite(deployments.faucet, faucetAbi, "drip") }])}>
        <Coins aria-hidden="true" /> {isBusy(tx.state) ? "Claiming…" : locked ? `Claim again in ${formatCountdown(wait)}` : "Claim 10,000 hUSDC"}
      </Button>
      {!isDeployed && !USE_MOCKS && <p className="text-sm text-muted-foreground">The faucet contract isn&apos;t configured on this site yet.</p>}
      <TxStatus state={tx.state} successText="10,000 hUSDC sent to your wallet." onDismiss={tx.reset} />
      <AddToken />
    </div>
  );
}

export function FaucetCard() {
  const w = useWallet();
  const hasWallet = useHasInjectedWallet() || USE_MOCKS;
  return (
    <section aria-label="Faucet" className="mt-8 rounded-2xl border bg-card p-6 shadow-[0_18px_50px_-28px_rgba(10,25,28,0.35)]">
      {w.isConnected && !w.wrongNetwork && w.address ? (
        <Claim address={w.address} />
      ) : w.isConnected ? (
        <Button className="h-12 w-full" onClick={w.switchToHedera} disabled={w.isSwitching}>Switch to Hedera testnet</Button>
      ) : hasWallet ? (
        <Button className="h-12 w-full" onClick={w.connect} disabled={w.isConnecting}>{w.isConnecting ? "Check MetaMask…" : "Connect MetaMask to claim"}</Button>
      ) : (
        <Button asChild className="h-12 w-full"><a href="https://metamask.io/download/" target="_blank" rel="noreferrer">Install MetaMask to claim</a></Button>
      )}
    </section>
  );
}
