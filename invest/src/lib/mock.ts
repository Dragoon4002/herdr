// Dev-only fixtures, loaded via dynamic import when NEXT_PUBLIC_MOCKS=1 (never set for prod builds).
import type { Address } from "viem";
import type { MirrorMessage } from "./hcs";
import type { AgentProfile, Fund, Position } from "./reads";

const E18 = 10n ** 18n;
const usd = (n: number) => BigInt(Math.round(n * 1e8));
const tok = (n: number) => BigInt(Math.round(n * 1e6)) * 10n ** 12n;
const addr = (n: number) => `0x${n.toString(16).padStart(40, "0")}` as Address;

const UAID = "uaid:aid:9Vn3kP2xQe7Rr4mZ;uid=0x00000000000000000000000000000000000a11fa;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:0.0.5122871";

const base = {
  totalSupply: 102_340n * E18, paused: false, uaid: UAID, decisionsTopic: "0.0.5122901",
  manager: "0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133" as Address, executor: "0x8b1f0c2E7a4D9e3B6f5A1c0D2e4F6a8B9c0D1e2F" as Address,
  tvlCap: 1_000_000_000_000n, maxTradeBps: 2000,
  pending: { depositUsdc: 4_500_000_000n, redeemShares: 1_200n * E18, investors: 3n },
};

export const mockFunds: Fund[] = [
  {
    ...base, address: addr(0xa11fa), name: "Herdr Alpha", symbol: "hALPHA", navUsd: usd(104_731.18), sharePriceUsd: usd(1.0234),
    holdings: [
      { address: addr(1), symbol: "hUSDC", decimals: 6, kind: "stable", balance: 38_120_550_000n, valueUsd: usd(38_120.55) },
      { address: addr(2), symbol: "hNVDA", decimals: 18, kind: "stock", balance: tok(201.3), valueUsd: usd(27_181.54) },
      { address: addr(3), symbol: "hBTC", decimals: 18, kind: "crypto", balance: tok(0.4123), valueUsd: usd(24_982.11) },
      { address: addr(4), symbol: "hSP500", decimals: 18, kind: "index", balance: tok(2.41), valueUsd: usd(14_446.98) },
    ],
    allowedAssets: ["hUSDC", "hNVDA", "hBTC", "hETH", "hSP500", "hNDX"].map((symbol, i) => ({ address: addr(i + 1), symbol })),
  },
  {
    ...base, address: addr(0xbe7a), name: "Hashgraph Macro Long/Short Opportunities Fund", symbol: "hMACRO",
    navUsd: usd(1_482_993.4), sharePriceUsd: usd(0.9871), paused: true, uaid: "", decisionsTopic: "",
    holdings: [
      { address: addr(1), symbol: "hUSDC", decimals: 6, kind: "stable", balance: 1_100_000_000_000n, valueUsd: usd(1_100_000) },
      { address: addr(5), symbol: "hETH", decimals: 18, kind: "crypto", balance: tok(110), valueUsd: usd(382_993.4) },
    ],
    allowedAssets: [{ address: addr(1), symbol: "hUSDC" }, { address: addr(5), symbol: "hETH" }],
  },
  { ...base, address: addr(0xc0de), name: "Fresh Fund", symbol: "hNEW", navUsd: 0n, sharePriceUsd: usd(1), totalSupply: 0n, holdings: [], allowedAssets: [], pending: { depositUsdc: 0n, redeemShares: 0n, investors: 0n } },
];

export const mockFund = (address: Address): Fund => {
  const fund = mockFunds.find((f) => f.address.toLowerCase() === address.toLowerCase());
  if (!fund) throw new Error("returned no data (\"0x\")");
  return fund;
};

export const mockPosition: Position = { shares: 4_250n * E18, usdcBalance: 2_500_000_000n, allowance: 0n, pendingDeposit: 500_000_000n, pendingRedeem: 0n, investor: true };

export const mockProfile: AgentProfile = { displayName: "Herdr Alpha AI", model: "qwen/qwen3.8-27b", accountId: "0.0.5122871", profileTopic: "0.0.5122899" };

const now = Math.floor(Date.now() / 1000);
const enc = (o: unknown) => btoa(unescape(encodeURIComponent(JSON.stringify(o))));
const msgs = (list: unknown[]): MirrorMessage[] =>
  list.map((o, i) => ({ sequence_number: list.length - i, consensus_timestamp: `${now - i * 300}.0`, message: enc(o) }));

const fund = "0x00000000000000000000000000000000000a11fa";
const decisions = msgs([
  { t: "settle", v: 1, fund, nav: "104731.18", share: "1.0234", deposits: 2, redemptions: 1, tx: "0x5e771e0b5e8f9a3c2d1e0f9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c", ts: now - 120 },
  { t: "trade", v: 1, fund, id: "dec-0042", in: "hUSDC", out: "hNVDA", amountIn: "4000", amountOut: "29.61", tx: "0x7ad3c1f00e9b8a7f6e5d4c3b2a19087f6e5d4c3b2a19087f6e5d4c3b2a190871", ts: now - 600 },
  { t: "decision", v: 1, uaid: UAID, fund, id: "dec-0042", asset: "hNVDA", verdict: "Buy", conf: 0.72, pUp: 0.71, summary: "Data-center revenue guidance raised again; bull case on supply easing outweighed bear concern on valuation. Risk desk capped the size at 4% of NAV.", hash: "sha256:9f2c1b7e", ts: now - 660 },
  { t: "decision", v: 1, uaid: UAID, fund, id: "dec-0041", asset: "hBTC", verdict: "Hold", conf: 0.55, pUp: 0.52, summary: "Funding flat, ETF flows mixed. Committee split 3–3; PM keeps the current 24% weight.", hash: "sha256:51ab0e33", ts: now - 3900 },
  { t: "trade", v: 1, fund, id: "dec-0040", in: "hETH", out: "hUSDC", amountIn: "2.4", amountOut: "8312.40", tx: "0x11c0ffee9b8a7f6e5d4c3b2a19087f6e5d4c3b2a19087f6e5d4c3b2a19087f6e", ts: now - 7300 },
  { t: "decision", v: 1, uaid: UAID, fund, id: "dec-0040", asset: "hETH", verdict: "Sell", conf: 0.81, pUp: 0.29, summary: "Unlock overhang and weakening L2 fees. Exit the full position to cash until the trend resets.", hash: "sha256:0de4aa10", ts: now - 7360 },
]);

const prices = msgs([
  { t: "px", v: 1, src: "hyperliquid", ts: now - 90, px: { hNVDA: "135.03", hBTC: "60591.20", hSP500: "5994.6" }, tx: "0x9a0b" },
  { t: "px", v: 1, src: "hyperliquid", ts: now - 1900, px: { hNVDA: "134.10", hETH: "3481.75", hTSLA: "251.4" }, tx: "0x9a0a" },
]);

export const mockTopic = (topic: string): MirrorMessage[] => (topic === "0.0.5122901" ? decisions : topic === "" ? [] : prices);
