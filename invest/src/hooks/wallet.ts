"use client";

import { useCallback, useReducer, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useConnect, useConnection, useDisconnect, useSwitchChain } from "wagmi";
import { waitForTransactionReceipt } from "wagmi/actions";
import { deployments } from "@/config/chain";
import type { Hash } from "viem";
import { hederaTestnet } from "@/config/chain";
import { idleTx, txReducer } from "@/lib/tx";
import { wagmiConfig } from "@/lib/wagmi";

const noop = () => () => {};

export function useHasInjectedWallet() {
  return useSyncExternalStore(noop, () => typeof window !== "undefined" && "ethereum" in window, () => true);
}

export function useWallet() {
  const { address, chainId, status } = useConnection();
  const connect = useConnect();
  const { disconnect } = useDisconnect();
  const switchChain = useSwitchChain();
  const connectWallet = useCallback(() => {
    const [connector] = wagmiConfig.connectors;
    connect.mutate({ connector, chainId: hederaTestnet.id });
  }, [connect]);
  return {
    address,
    isConnected: status === "connected",
    isConnecting: status === "connecting" || status === "reconnecting" || connect.isPending,
    wrongNetwork: status === "connected" && chainId !== hederaTestnet.id,
    connectError: connect.error,
    connect: connectWallet,
    disconnect: () => disconnect(),
    switchToHedera: () => switchChain.mutate({ chainId: hederaTestnet.id }),
    isSwitching: switchChain.isPending,
  };
}

const RECEIPT_TIMEOUT_MS = 60_000;

// Hedera records failed relays (e.g. WRONG_NONCE) that never get a clean EVM receipt, so the mirror node has the real result.
async function mirrorResult(hash: Hash): Promise<string> {
  const res = await fetch(`${deployments.mirror}/api/v1/contracts/results/${hash}`).catch(() => null);
  if (!res?.ok) return "";
  return ((await res.json()) as { result?: string }).result ?? "";
}

async function confirm(hash: Hash) {
  const receipt = await waitForTransactionReceipt(wagmiConfig, { hash, timeout: RECEIPT_TIMEOUT_MS }).catch(() => null);
  if (receipt?.status === "success") return;
  const result = await mirrorResult(hash);
  if (result === "SUCCESS") return;
  throw new Error(result ? `Hedera rejected the transaction: ${result}` : "The transaction did not confirm on Hedera.");
}

export type TxStep = { label: string; send: () => Promise<Hash> };

// Runs wallet writes one after another, tracking each through the tx state machine.
export function useTxFlow() {
  const [state, dispatch] = useReducer(txReducer, idleTx);
  const queryClient = useQueryClient();
  const run = useCallback(
    async (steps: TxStep[]) => {
      try {
        for (const [i, step] of steps.entries()) {
          dispatch({ type: "sign", step: i + 1, total: steps.length, label: step.label });
          const hash = await step.send();
          dispatch({ type: "submitted", hash });
          await confirm(hash);
          dispatch({ type: "confirmed" });
        }
      } catch (error) {
        dispatch({ type: "fail", error });
      } finally {
        queryClient.invalidateQueries();
      }
    },
    [queryClient],
  );
  return { state, run, reset: () => dispatch({ type: "reset" }) };
}
