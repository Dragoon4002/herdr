import { zeroAddress, type Address } from "viem";
import { deployments, isDeployed, tokenByAddress, usdc, USE_MOCKS, type TokenKind } from "@/config/chain";
import { erc20Abi, factoryAbi, faucetAbi, vaultAbi } from "./abi";
import { decodeBase64Utf8, parseUaid, profileTopicFromMemo, type MirrorMessage } from "./hcs";
import { publicClient } from "./wagmi";

export type Holding = { address: Address; symbol: string; decimals: number; kind: TokenKind | "unknown"; balance: bigint; valueUsd: bigint };

export type Fund = {
  address: Address; name: string; symbol: string;
  navUsd: bigint; sharePriceUsd: bigint; totalSupply: bigint; paused: boolean;
  holdings: Holding[]; uaid: string; decisionsTopic: string;
  manager: Address; executor: Address; allowedAssets: { address: Address; symbol: string }[];
  tvlCap: bigint; maxTradeBps: number;
  pending: { depositUsdc: bigint; redeemShares: bigint; investors: bigint };
};

export type Position = { shares: bigint; usdcBalance: bigint; allowance: bigint; pendingDeposit: bigint; pendingRedeem: bigint; investor: boolean };

export type AgentProfile = { displayName?: string; model?: string; accountId?: string; profileTopic?: string };

// Prod builds alias @/lib/mock to an empty module (next.config.ts); only reached when USE_MOCKS.
const mocks = () => import("@/lib/mock");

const vaultRead = <T>(address: Address, functionName: string, args: unknown[] = []) =>
  publicClient.readContract({ address, abi: vaultAbi, functionName, args } as never) as Promise<T>;

export async function fetchFundAddresses(): Promise<Address[]> {
  if (USE_MOCKS) return (await mocks()).mockFunds.map((f) => f.address);
  if (!isDeployed) return [];
  return [...(await publicClient.readContract({ address: deployments.factory, abi: factoryAbi, functionName: "funds" }))];
}

function toHoldings([tokens, balances, values]: readonly [readonly Address[], readonly bigint[], readonly bigint[]]): Holding[] {
  return tokens.map((address, i) => {
    const info = tokenByAddress(address);
    return {
      address, balance: balances[i], valueUsd: values[i],
      symbol: info?.symbol ?? `${address.slice(0, 6)}…`, decimals: info?.decimals ?? 18, kind: info?.kind ?? "unknown",
    };
  });
}

export async function fetchFund(address: Address): Promise<Fund> {
  if (USE_MOCKS) return (await mocks()).mockFund(address);
  const r = <T>(fn: string) => vaultRead<T>(address, fn);
  const [name, symbol, navUsd, sharePriceUsd, totalSupply, paused, holdings, uaid, decisionsTopic, manager, executor, allowed, tvlCap, maxTradeBps, totals] =
    await Promise.all([
      r<string>("name"), r<string>("symbol"), r<bigint>("navUsd"), r<bigint>("sharePriceUsd"), r<bigint>("totalSupply"),
      r<boolean>("paused"), r<[Address[], bigint[], bigint[]]>("holdings"), r<string>("uaid"), r<string>("decisionsTopic"),
      r<Address>("manager"), r<Address>("executor"), r<Address[]>("allowedAssets"), r<bigint>("tvlCap"), r<number>("maxTradeBps"),
      r<[bigint, bigint, bigint]>("pendingTotals"),
    ]);
  return {
    address, name, symbol, navUsd, sharePriceUsd, totalSupply, paused, uaid, decisionsTopic, manager, executor, tvlCap, maxTradeBps,
    holdings: toHoldings(holdings),
    allowedAssets: allowed.map((a) => ({ address: a, symbol: tokenByAddress(a)?.symbol ?? `${a.slice(0, 6)}…` })),
    pending: { depositUsdc: totals[0], redeemShares: totals[1], investors: totals[2] },
  };
}

export async function fetchPosition(vault: Address, user: Address): Promise<Position> {
  if (USE_MOCKS) return (await mocks()).mockPosition;
  const [shares, pendingOf, usdcBalance, allowance, investor] = await Promise.all([
    vaultRead<bigint>(vault, "balanceOf", [user]),
    vaultRead<[bigint, bigint]>(vault, "pendingOf", [user]),
    publicClient.readContract({ address: usdc.address, abi: erc20Abi, functionName: "balanceOf", args: [user] }),
    publicClient.readContract({ address: usdc.address, abi: erc20Abi, functionName: "allowance", args: [user, vault] }),
    // Vaults from before the allowlist have no isInvestor and take anyone's deposit.
    vaultRead<boolean>(vault, "isInvestor", [user]).catch(() => true),
  ]);
  return { shares, usdcBalance, allowance, pendingDeposit: pendingOf[0], pendingRedeem: pendingOf[1], investor };
}

export async function fetchUsdcBalance(user: Address): Promise<bigint> {
  if (USE_MOCKS || usdc.address === zeroAddress) return USE_MOCKS ? 2_500_000_000n : 0n;
  return publicClient.readContract({ address: usdc.address, abi: erc20Abi, functionName: "balanceOf", args: [user] });
}

export async function fetchNextDripAt(user: Address): Promise<number> {
  if (USE_MOCKS || !isDeployed) return 0;
  const at = await publicClient.readContract({ address: deployments.faucet, abi: faucetAbi, functionName: "nextDripAt", args: [user] });
  return Number(at);
}

export async function fetchTopicMessages(topic: string, limit = 50): Promise<MirrorMessage[]> {
  if (USE_MOCKS) return (await mocks()).mockTopic(topic);
  if (!/^\d+\.\d+\.[1-9]\d*$/.test(topic)) return [];
  const res = await fetch(`${deployments.mirror}/api/v1/topics/${topic}/messages?order=desc&limit=${limit}`);
  if (res.status === 404) return [];
  if (!res.ok) throw new Error(`Mirror node returned ${res.status}`);
  return ((await res.json()) as { messages: MirrorMessage[] }).messages ?? [];
}

// UAID nativeId → account memo (HCS-11 pointer) → newest profile message.
export async function fetchAgentProfile(uaid: string): Promise<AgentProfile> {
  if (USE_MOCKS) return (await mocks()).mockProfile;
  const { accountId } = parseUaid(uaid);
  if (!accountId) return {};
  const acct = await fetch(`${deployments.mirror}/api/v1/accounts/${accountId}`).then((r) => (r.ok ? r.json() : {}));
  const profileTopic = profileTopicFromMemo((acct as { memo?: string }).memo ?? "");
  if (!profileTopic) return { accountId };
  const [latest] = await fetchTopicMessages(profileTopic, 1);
  const profile = latest ? parseProfile(latest.message) : {};
  return { accountId, profileTopic, ...profile };
}

function parseProfile(b64: string): Pick<AgentProfile, "displayName" | "model"> {
  try {
    const p = JSON.parse(decodeBase64Utf8(b64)) as { display_name?: string; properties?: { model?: string } };
    return { displayName: p.display_name, model: p.properties?.model };
  } catch {
    return {};
  }
}
