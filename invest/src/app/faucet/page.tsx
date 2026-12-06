import type { Metadata } from "next";
import { FaucetCard } from "@/components/faucet-card";

export const metadata: Metadata = { title: "Faucet" };

export default function FaucetPage() {
  return (
    <div className="mx-auto max-w-6xl space-y-8 px-4 pt-6 sm:px-6">
      <div className="relative w-full overflow-hidden rounded-2xl p-6 text-white sm:p-10">
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src="/banner.png" alt="" width={1500} height={500} className="absolute inset-0 h-full w-full object-cover object-right" />
        <div className="absolute inset-0 bg-black/40" />
        <div className="relative z-10 space-y-4">
          <h1 className="text-4xl font-bold tracking-tight">Get test hUSDC</h1>
          <p className="max-w-lg text-base text-white/80">Claim 10,000 hUSDC on Hedera testnet once every 24 hours, then deposit it into any fund.</p>
        </div>
      </div>
      <div className="mx-auto max-w-lg">
        <FaucetCard />
      </div>
    </div>
  );
}
