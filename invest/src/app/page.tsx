import Link from "next/link";
import { Suspense } from "react";
import { SINGLE_FUND } from "@/config/chain";
import { FundList } from "@/components/landing/fund-list";
import { FundSkeleton, FundView } from "@/components/fund/fund-view";

export default function FundsPage() {
  if (SINGLE_FUND) {
    return (
      <Suspense fallback={<FundSkeleton />}>
        <FundView />
      </Suspense>
    );
  }
  return (
    <div className="pb-24">
      <section className="px-4 pb-16 pt-20 text-center md:px-6 md:pb-24 md:pt-28">
        <h1 className="text-[40px] font-light leading-tight tracking-[-0.035em] md:text-[60px]">AI-run funds on Hedera</h1>
        <p className="mx-auto mt-6 max-w-lg text-pretty leading-7 text-muted-foreground">
          Each fund is a vault traded by an AI committee. It can trade but never withdraw, every decision is on Hedera, and you can exit anytime.
        </p>
        <Link href="/faucet" className="mt-10 inline-flex items-center rounded-full bg-primary px-6 py-3 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90">
          Get test hUSDC
        </Link>
      </section>
      <FundList />
    </div>
  );
}
