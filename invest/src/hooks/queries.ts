"use client";

import { useQuery } from "@tanstack/react-query";
import { simulateContract } from "wagmi/actions";
import type { Address } from "viem";
import { deployments, USE_MOCKS } from "@/config/chain";
import { vaultAbi } from "@/lib/abi";
import { buildTimeline, latestPrices } from "@/lib/hcs";
import { fetchAgentProfile, fetchFund, fetchFundAddresses, fetchNextDripAt, fetchPosition, fetchTopicMessages, fetchUsdcBalance } from "@/lib/reads";
import { isStalePriceError } from "@/lib/tx";
import { wagmiConfig } from "@/lib/wagmi";

const FUND_REFRESH_MS = 15_000;
const FEED_REFRESH_MS = 5_000;

export function useFundAddresses() {
  return useQuery({ queryKey: ["funds"], queryFn: fetchFundAddresses, refetchInterval: 60_000 });
}

export function useFund(address: Address | undefined) {
  return useQuery({ queryKey: ["fund", address], queryFn: () => fetchFund(address!), enabled: !!address, refetchInterval: FUND_REFRESH_MS, retry: 1 });
}

export function usePosition(vault: Address | undefined, user: Address | undefined) {
  return useQuery({ queryKey: ["position", vault, user], queryFn: () => fetchPosition(vault!, user!), enabled: !!vault && !!user, refetchInterval: FUND_REFRESH_MS });
}

export function useUsdcBalance(user: Address | undefined) {
  return useQuery({ queryKey: ["usdc", user], queryFn: () => fetchUsdcBalance(user!), enabled: !!user });
}

export function useNextDripAt(user: Address | undefined) {
  return useQuery({ queryKey: ["nextDrip", user], queryFn: () => fetchNextDripAt(user!), enabled: !!user });
}

export function useDecisionFeed(topic: string | undefined) {
  return useQuery({
    queryKey: ["topic", topic], queryFn: () => fetchTopicMessages(topic!), enabled: topic !== undefined,
    refetchInterval: FEED_REFRESH_MS, select: buildTimeline,
  });
}

export function usePriceLog() {
  return useQuery({
    queryKey: ["topic", deployments.pricesTopic], queryFn: () => fetchTopicMessages(deployments.pricesTopic, 25),
    refetchInterval: 30_000, select: latestPrices,
  });
}

export function useAgentProfile(uaid: string | undefined) {
  return useQuery({ queryKey: ["profile", uaid], queryFn: () => fetchAgentProfile(uaid!), enabled: !!uaid, staleTime: Infinity, retry: false });
}

export type SettleCheck = { ok: true } | { ok: false; stale: boolean; error: unknown };

// Dry-run settle() so a stale oracle disables the button instead of failing in MetaMask.
export function useSettleCheck(vault: Address | undefined, account: Address | undefined) {
  return useQuery({
    queryKey: ["settleCheck", vault, account],
    enabled: !!vault,
    refetchInterval: 30_000,
    queryFn: async (): Promise<SettleCheck> => {
      if (USE_MOCKS) return { ok: false, stale: true, error: new Error("StalePrice") };
      try {
        await simulateContract(wagmiConfig, { address: vault!, abi: vaultAbi, functionName: "settle", account });
        return { ok: true };
      } catch (error) {
        return { ok: false, stale: isStalePriceError(error), error };
      }
    },
  });
}
