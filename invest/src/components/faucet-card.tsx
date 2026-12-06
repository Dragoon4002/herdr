"use client";

import { useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { watchAsset } from "wagmi/actions";
import { deployments, isDeployed, usdc, USE_MOCKS } from "@/config/chain";
import { useNextDripAt, useUsdcBalance } from "@/hooks/queries";
import { useTxFlow, useWallet } from "@/hooks/wallet";
import { faucetAbi } from "@/lib/abi";
import { formatAmount, formatCountdown } from "@/lib/format";
import { humanizeError, isBusy } from "@/lib/tx";
import { wagmiConfig } from "@/lib/wagmi";
import { simulateAndWrite } from "@/lib/writes";
import { TxStatus } from "@/components/tx-status";
import { ConnectWalletButton } from "@/components/wallet-button";

const CTA = "block w-full rounded-2xl bg-[#e2a9f1] py-4 text-center text-lg font-medium text-gray-900 transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-50";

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
      <button type="button" onClick={add} className="inline-flex items-center gap-2 rounded-full border border-border bg-background/60 px-4 py-2 text-sm font-medium hover:border-muted-foreground/50">
        <Plus className="size-4" aria-hidden="true" /> Add hUSDC to MetaMask
      </button>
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
  const busy = isBusy(tx.state);
  return (
    <div className="space-y-5">
      <dl className="flex items-start">
        <div className="flex flex-1 flex-col-reverse">
          <dt className="mt-1 text-sm text-muted-foreground">Your hUSDC</dt>
          <dd className="num text-3xl font-medium">{balance.data === undefined ? "…" : formatAmount(balance.data, usdc.decimals, 2)}</dd>
        </div>
        <div className="mx-6 h-14 w-px self-center bg-border" aria-hidden="true" />
        <div className="flex flex-1 flex-col-reverse">
          <dt className="mt-1 text-sm text-muted-foreground">Next claim</dt>
          <dd className="num text-3xl font-medium">{next.isPending ? "…" : locked ? formatCountdown(wait) : "Ready"}</dd>
        </div>
      </dl>
      <button
        type="button"
        className={CTA}
        disabled={locked || busy || !isDeployed}
        onClick={() => tx.run([{ label: "Claim hUSDC", send: () => simulateAndWrite(deployments.faucet, faucetAbi, "drip") }])}
      >
        {busy ? "Claiming…" : locked ? `Claim again in ${formatCountdown(wait)}` : "Claim 10,000 hUSDC"}
      </button>
      {!isDeployed && !USE_MOCKS && <p className="text-sm text-muted-foreground">The faucet contract isn&apos;t configured on this site yet.</p>}
      <TxStatus state={tx.state} successText="10,000 hUSDC sent to your wallet." onDismiss={tx.reset} />
      <AddToken />
    </div>
  );
}

export function FaucetCard() {
  const w = useWallet();
  return (
    <section aria-label="Faucet" className="mt-8 space-y-5 rounded-2xl border border-border bg-card p-6">
      {w.isConnected && !w.wrongNetwork && w.address ? (
        <Claim address={w.address} />
      ) : (
        <>
          <p className="text-sm text-muted-foreground">Connect MetaMask on Hedera testnet to claim.</p>
          <ConnectWalletButton />
        </>
      )}
    </section>
  );
}
