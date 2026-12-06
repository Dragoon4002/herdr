import type { Metadata } from "next";
import { FaucetCard } from "@/components/faucet-card";

export const metadata: Metadata = { title: "Faucet" };

export default function FaucetPage() {
  return (
    <div className="w-full px-4 pb-24 md:px-6">
      <section className="pb-12 pt-20 text-center md:pt-28">
        <h1 className="text-[40px] font-light leading-tight tracking-[-0.035em] md:text-[60px]">Get test hUSDC</h1>
        <p className="mx-auto mt-6 max-w-lg text-pretty leading-7 text-muted-foreground">Claim 10,000 hUSDC on Hedera testnet once every 24 hours, then deposit it into any fund.</p>
      </section>
      <div className="mx-auto max-w-lg">
        <FaucetCard />
      </div>
    </div>
  );
}
