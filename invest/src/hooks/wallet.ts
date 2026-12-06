"use client";

import { useCallback, useReducer, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useConnect, useConnection, useDisconnect, useSwitchChain } from "wagmi";
import { waitForTransactionReceipt } from "wagmi/actions";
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
          const receipt = await waitForTransactionReceipt(wagmiConfig, { hash });
          if (receipt.status === "reverted") throw new Error("The transaction reverted on-chain.");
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
