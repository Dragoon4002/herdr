import type { Metadata } from "next";
import { StrategyBuilder } from "@/components/strategies/strategy-builder";

export const metadata: Metadata = { title: "New strategy" };

export default function NewStrategyPage() {
  return <StrategyBuilder />;
}
