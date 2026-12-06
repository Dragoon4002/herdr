import { Suspense } from "react";
import type { Metadata } from "next";
import { FundView, FundSkeleton } from "@/components/fund/fund-view";

export const metadata: Metadata = { title: "Fund" };

export default function FundPage() {
  return (
    <Suspense fallback={<FundSkeleton />}>
      <FundView />
    </Suspense>
  );
}
