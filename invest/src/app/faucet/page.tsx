import type { Metadata } from "next";
import { FaucetCard } from "@/components/faucet-card";

export const metadata: Metadata = { title: "Faucet" };

export default function FaucetPage() {
  return (
    <div className="mx-auto max-w-xl px-4 py-14 sm:px-6">
      <h1 className="text-4xl font-semibold">Get test hUSDC</h1>
      <p className="mt-3 text-muted-foreground">Claim 10,000 hUSDC on Hedera testnet once every 24 hours, then deposit it into any fund.</p>
      <FaucetCard />
    </div>
  );
}
