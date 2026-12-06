"use client";

import { LogOut, TriangleAlert, Wallet } from "lucide-react";
import { useHasInjectedWallet, useWallet } from "@/hooks/wallet";
import { shortAddress } from "@/lib/format";
import { USE_MOCKS } from "@/config/chain";

const chip = "inline-flex h-9 items-center gap-2 rounded-lg px-3 text-sm font-medium transition-colors";

export function WalletButton() {
  const w = useWallet();
  const hasWallet = useHasInjectedWallet();
  if (w.isConnected && w.address) {
    return (
      <div className="flex items-center gap-1">
        <span className={`${chip} num bg-pine-800 font-mono text-bone`} title={w.address}>
          <span aria-hidden="true" className={`size-2 rounded-full ${w.wrongNetwork ? "bg-bear" : "bg-[#4fd1a0]"}`} />
          <span className="sr-only">Connected as </span>
          {shortAddress(w.address)}
        </span>
        <button type="button" onClick={w.disconnect} aria-label="Disconnect wallet" className="grid size-9 place-items-center rounded-lg text-lichen hover:bg-pine-800 hover:text-bone">
          <LogOut className="size-4" aria-hidden="true" />
        </button>
      </div>
    );
  }
  if (!hasWallet && !USE_MOCKS) {
    return (
      <a href="https://metamask.io/download/" target="_blank" rel="noreferrer" className={`${chip} bg-brass text-pine hover:bg-brass/85`}>
        <Wallet className="size-4" aria-hidden="true" /> Install MetaMask
      </a>
    );
  }
  return (
    <button type="button" onClick={w.connect} disabled={w.isConnecting} className={`${chip} bg-brass text-pine hover:bg-brass/85 disabled:opacity-70`}>
      <Wallet className="size-4" aria-hidden="true" />
      {w.isConnecting ? "Connecting…" : <>Connect <span className="hidden sm:inline">MetaMask</span></>}
    </button>
  );
}

export function NetworkBanner() {
  const w = useWallet();
  if (!w.wrongNetwork) return null;
  return (
    <div role="alert" className="bg-brass text-pine">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5 text-sm sm:px-6">
        <TriangleAlert className="size-4 shrink-0" aria-hidden="true" />
        <p className="min-w-0 flex-1">Your wallet is on another network. Herdr funds live on Hedera testnet.</p>
        <button type="button" onClick={w.switchToHedera} disabled={w.isSwitching} className="rounded-md bg-pine px-3 py-1.5 font-medium text-bone hover:bg-pine-800 disabled:opacity-70">
          {w.isSwitching ? "Check MetaMask…" : "Switch to Hedera testnet"}
        </button>
      </div>
    </div>
  );
}
