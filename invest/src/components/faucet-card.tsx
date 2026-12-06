"use client";

import { useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { useBalance } from "wagmi";
import { watchAsset } from "wagmi/actions";
import { deployments, isDeployed, usdc, USE_MOCKS } from "@/config/chain";
import { useNextDripAt, useUsdcBalance } from "@/hooks/queries";
import { useTxFlow, useWallet } from "@/hooks/wallet";
import { faucetAbi } from "@/lib/abi";
import { formatAmount, formatCountdown } from "@/lib/format";
import { humanizeError, isBusy } from "@/lib/tx";
import { wagmiConfig } from "@/lib/wagmi";
import { simulateAndWrite } from "@/lib/writes";
import { TokenLogo } from "@/components/fund-bits";
import { TxStatus } from "@/components/tx-status";
import { ConnectWalletButton } from "@/components/wallet-button";

const CTA = "block w-full rounded-2xl py-3.5 text-center text-[15px] font-medium bg-primary text-primary-foreground transition-[background-color,border-radius] duration-200 hover:rounded-3xl hover:bg-primary/90 disabled:cursor-not-allowed disabled:bg-secondary disabled:text-muted-foreground";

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
      <button type="button" onClick={add} className="inline-flex items-center gap-2 rounded-full border border-border bg-secondary/40 px-4 py-2 text-sm hover:bg-secondary">
        <Plus className="size-4" aria-hidden="true" /> Add hUSDC to MetaMask
      </button>
      <span role="status" className="text-sm text-muted-foreground">{note}</span>
    </div>
  );
}

const HBAR_FAUCET = "https://portal.hedera.com/faucet";

// A fresh EVM address isn't a Hedera account until it receives HBAR, and gas is paid in HBAR, so claims fail with "Missing or invalid parameters".
function NoGas({ address }: { address: string }) {
  return (
    <div className="space-y-2 rounded-2xl border border-warning/30 bg-warning/10 p-4 text-sm">
      <p className="font-medium text-warning">This wallet has no test HBAR for gas.</p>
      <p className="text-muted-foreground">
        Get free testnet HBAR at{" "}
        <a href={HBAR_FAUCET} target="_blank" rel="noreferrer" className="text-foreground underline underline-offset-4">portal.hedera.com/faucet</a>{" "}
        for <span className="num break-all text-foreground">{address}</span>, then claim here.
      </p>
    </div>
  );
}

function Claim({ address }: { address: `0x${string}` }) {
  const now = useNow();
  const hbar = useBalance({ address, query: { refetchInterval: 10_000 } });
  const noGas = !USE_MOCKS && hbar.data?.value === 0n;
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
          <dt className="mt-1 flex items-center gap-1.5 text-sm text-muted-foreground"><TokenLogo symbol="hUSDC" size={16} />Your hUSDC</dt>
          <dd className="num text-3xl font-light tracking-tight">{balance.data === undefined ? "…" : formatAmount(balance.data, usdc.decimals, 2)}</dd>
        </div>
        <div className="mx-6 h-14 w-px self-center bg-border" aria-hidden="true" />
        <div className="flex flex-1 flex-col-reverse">
          <dt className="mt-1 text-sm text-muted-foreground">Next claim</dt>
          <dd className="num text-3xl font-light tracking-tight">{next.isPending ? "…" : locked ? formatCountdown(wait) : "Ready"}</dd>
        </div>
      </dl>
      <button
        type="button"
        className={CTA}
        disabled={locked || busy || !isDeployed || noGas}
        onClick={() => tx.run([{ label: "Claim hUSDC", send: () => simulateAndWrite(deployments.faucet, faucetAbi, "drip") }])}
      >
        {busy ? "Claiming…" : locked ? `Claim again in ${formatCountdown(wait)}` : "Claim 10,000 hUSDC"}
      </button>
      {noGas && <NoGas address={address} />}
      {!isDeployed && !USE_MOCKS && <p className="text-sm text-muted-foreground">The faucet contract isn&apos;t configured on this site yet.</p>}
      <TxStatus state={tx.state} successText="10,000 hUSDC sent to your wallet." onDismiss={tx.reset} />
      <AddToken />
    </div>
  );
}

export function FaucetCard() {
  const w = useWallet();
  return (
    <section aria-label="Faucet" className="space-y-5 rounded-[28px] border border-border bg-secondary/60 p-6">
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
