import type { Metadata } from "next";
import { FundView } from "@/components/fund/fund-view";

export const metadata: Metadata = { title: "Fund" };

export default function FundPage() {
  return <FundView />;
}
