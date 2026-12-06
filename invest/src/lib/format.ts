import { formatUnits } from "viem";

const USD_DECIMALS = 8;

const usdFmt = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 });
const usdCompactFmt = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", notation: "compact", maximumFractionDigits: 2 });

export function usdFromE8(value: bigint): number {
  return Number(formatUnits(value, USD_DECIMALS));
}

export function formatUsd(value: number, opts: { compact?: boolean } = {}): string {
  if (!Number.isFinite(value)) return "—";
  if (opts.compact && Math.abs(value) >= 100_000) return usdCompactFmt.format(value);
  return usdFmt.format(value);
}

export function formatUsdE8(value: bigint, opts: { compact?: boolean } = {}): string {
  return formatUsd(usdFromE8(value), opts);
}

export function formatSharePrice(valueE8: bigint): string {
  return `$${usdFromE8(valueE8).toFixed(4)}`;
}

export function formatAmount(value: bigint, decimals: number, maxFraction = 4): string {
  const n = Number(formatUnits(value, decimals));
  const digits = n !== 0 && Math.abs(n) < 1 ? Math.max(maxFraction, 6) : maxFraction;
  return new Intl.NumberFormat("en-US", { maximumFractionDigits: digits }).format(n);
}

export function formatPercent(fraction: number, digits = 1): string {
  if (!Number.isFinite(fraction)) return "—";
  return `${(fraction * 100).toFixed(digits)}%`;
}

// return since the $1.00 launch, at the 4-decimal precision the share price is shown with
export function sinceInception(sharePriceE8: bigint): number {
  return Math.round(usdFromE8(sharePriceE8) * 10_000) / 10_000 - 1;
}

export function formatSignedPercent(fraction: number): string {
  const sign = fraction > 0 ? "+" : fraction < 0 ? "−" : "";
  return `${sign}${Math.abs(fraction * 100).toFixed(2)}%`;
}

export function shortAddress(addr: string): string {
  return addr.length > 12 ? `${addr.slice(0, 6)}…${addr.slice(-4)}` : addr;
}

export function shortHash(hash: string): string {
  return hash.length > 14 ? `${hash.slice(0, 8)}…${hash.slice(-6)}` : hash;
}

export function timeAgo(tsSeconds: number, nowMs = Date.now()): string {
  const diff = Math.max(0, Math.round(nowMs / 1000 - tsSeconds));
  if (diff < 45) return "just now";
  if (diff < 3600) return `${Math.round(diff / 60)} min ago`;
  if (diff < 86_400) return `${Math.round(diff / 3600)} h ago`;
  return `${Math.round(diff / 86_400)} d ago`;
}

export function formatCountdown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(Math.floor(s / 3600))}:${pad(Math.floor((s % 3600) / 60))}:${pad(s % 60)}`;
}

// Accepts user-typed decimals; returns null when the string can't be a token amount.
export function sanitizeAmount(input: string, decimals: number): string | null {
  const trimmed = input.trim().replace(/,/g, "");
  if (!/^\d*\.?\d*$/.test(trimmed) || trimmed === "" || trimmed === ".") return null;
  const [, frac = ""] = trimmed.split(".");
  return frac.length > decimals ? null : trimmed;
}
