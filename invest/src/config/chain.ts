import { defineChain, getAddress, isAddress, zeroAddress, type Address } from "viem";
import raw from "./deployments.json";

export type TokenKind = "stable" | "crypto" | "stock" | "index";
export type TokenInfo = { symbol: string; address: Address; decimals: number; kind: TokenKind; source: string };

export const deployments = raw as Omit<typeof raw, "tokens" | "factory" | "faucet"> & {
  factory: Address;
  faucet: Address;
  tokens: TokenInfo[];
};

export const hederaTestnet = defineChain({
  id: 296,
  name: "Hedera Testnet",
  nativeCurrency: { name: "HBAR", symbol: "HBAR", decimals: 18 },
  rpcUrls: { default: { http: [deployments.rpc] } },
  blockExplorers: { default: { name: "HashScan", url: deployments.hashscan } },
  testnet: true,
});

export const usdc = deployments.tokens.find((t) => t.symbol === "hUSDC")!;

export const isDeployed = deployments.factory !== zeroAddress;

export const USE_MOCKS = process.env.NEXT_PUBLIC_MOCKS === "1";

// Self-hosted portals serve one fund: set it and the fund list, other funds and the Funds link disappear.
const fundEnv = process.env.NEXT_PUBLIC_FUND_ADDRESS ?? "";
export const SINGLE_FUND: Address | undefined = isAddress(fundEnv) ? getAddress(fundEnv) : undefined;

export function tokenByAddress(address: string): TokenInfo | undefined {
  const lower = address.toLowerCase();
  return deployments.tokens.find((t) => t.address.toLowerCase() === lower);
}

export const hashscan = {
  tx: (hash: string) => `${deployments.hashscan}/transaction/${hash}`,
  address: (addr: string) => `${deployments.hashscan}/account/${addr}`,
  contract: (addr: string) => `${deployments.hashscan}/contract/${addr}`,
  topic: (id: string) => `${deployments.hashscan}/topic/${id}`,
  // HashScan resolves a topic message by its consensus timestamp.
  message: (consensusTs: string) => `${deployments.hashscan}/transaction/${consensusTs}`,
};
