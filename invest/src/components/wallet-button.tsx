"use client";

import { TriangleAlert } from "lucide-react";
import { useHasInjectedWallet, useWallet } from "@/hooks/wallet";
import { shortAddress } from "@/lib/format";
import { USE_MOCKS } from "@/config/chain";
import { cn } from "@/lib/utils";

const PILL = "inline-flex items-center gap-2 rounded-full bg-[#e2a9f1] px-4 py-2 sm:px-5 text-sm font-medium text-gray-900 transition-opacity hover:opacity-90 disabled:opacity-70";

export function WalletButton() {
  const w = useWallet();
  const hasWallet = useHasInjectedWallet() || USE_MOCKS;
  if (w.isConnected && w.address) {
    return (
      <button type="button" onClick={w.disconnect} className={cn(PILL, "num")} title={`Connected as ${w.address}. Click to disconnect.`} aria-label={`Disconnect ${shortAddress(w.address)}`}>
        {w.wrongNetwork && <span aria-hidden="true" className="size-2 rounded-full bg-red-600" />}
        {shortAddress(w.address).replace("…", "...")}
      </button>
    );
  }
  if (!hasWallet) {
    return <a href="https://metamask.io/download/" target="_blank" rel="noreferrer" className={PILL}>Install MetaMask</a>;
  }
  return (
    <button type="button" onClick={w.connect} disabled={w.isConnecting} className={PILL}>
      {w.isConnecting ? "Connecting…" : "Connect"}
    </button>
  );
}

// Full-width card button, matching Ghost's ConnectWalletButton.
export function ConnectWalletButton() {
  const w = useWallet();
  const hasWallet = useHasInjectedWallet() || USE_MOCKS;
  const cls = "block w-full cursor-pointer rounded-2xl bg-[#e2a9f1] py-4 text-center text-lg font-medium text-gray-900 transition-opacity hover:opacity-90 disabled:opacity-70";
  if (w.isConnected) {
    return <button type="button" onClick={w.switchToHedera} disabled={w.isSwitching} className={cls}>{w.isSwitching ? "Check MetaMask…" : "Switch to Hedera testnet"}</button>;
  }
  if (!hasWallet) return <a href="https://metamask.io/download/" target="_blank" rel="noreferrer" className={cls}>Install MetaMask</a>;
  return <button type="button" onClick={w.connect} disabled={w.isConnecting} className={cls}>{w.isConnecting ? "Check MetaMask…" : "Connect Wallet"}</button>;
}

export function NetworkBanner() {
  const w = useWallet();
  if (!w.wrongNetwork) return null;
  return (
    <div role="alert" className="border-y border-[#e2a9f1]/30 bg-[#e2a9f1]/10">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-2.5 text-sm sm:px-6">
        <TriangleAlert className="size-4 shrink-0 text-pink" aria-hidden="true" />
        <p className="min-w-0 flex-1">Your wallet is on another network. Herdr funds live on Hedera testnet.</p>
        <button type="button" onClick={w.switchToHedera} disabled={w.isSwitching} className="rounded-full bg-[#e2a9f1] px-4 py-1.5 font-medium text-gray-900 hover:opacity-90 disabled:opacity-70">
          {w.isSwitching ? "Check MetaMask…" : "Switch to Hedera testnet"}
        </button>
      </div>
    </div>
  );
}
