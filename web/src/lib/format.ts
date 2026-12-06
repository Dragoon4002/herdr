import type { CashBalance, Wallet } from "./api/types";

const DECIMAL_RE = /^(-?)(\d+)(?:\.(\d+))?$/;

export const walletBalances = (w: Wallet): CashBalance[] =>
  Object.entries(w.balances ?? {})
    .map(([asset, b]) => ({ asset, ...b }))
    .sort((a, b) => a.asset.localeCompare(b.asset));

export function fromUnits(amount: string, decimals: number): string {
  const negative = amount.startsWith("-");
  const digits = (negative ? amount.slice(1) : amount).padStart(decimals + 1, "0");
  const whole = digits.slice(0, digits.length - decimals).replace(/^0+(?=\d)/, "");
  const frac = digits.slice(digits.length - decimals).replace(/0+$/, "");
  const value = frac ? `${whole}.${frac}` : whole;
  return negative && value !== "0" ? `-${value}` : value;
}

export function toUnits(value: string, decimals: number): string {
  const match = DECIMAL_RE.exec(value.trim());
  if (!match) throw new Error(`Not a number: ${value}`);
  const [, sign, whole, frac = ""] = match;
  if (frac.length > decimals) throw new Error(`Max ${decimals} decimal places`);
  const units = (whole + frac.padEnd(decimals, "0")).replace(/^0+(?=\d)/, "");
  return sign && units !== "0" ? `-${units}` : units;
}

const usd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });

export function formatUsd(value: string | number): string {
  return usd.format(Number(value));
}

export function formatPct(value: number, digits = 2): string {
  const sign = value > 0 ? "+" : value < 0 ? "-" : "";
  return `${sign}${Math.abs(value).toFixed(digits)}%`;
}

export function formatPrice(px: string | number): string {
  const n = Number(px);
  const abs = Math.abs(n);
  const significant = abs >= 1 ? 2 : Math.max(2, 3 - Math.floor(Math.log10(abs || 1)));
  return n.toLocaleString("en-US", {
    minimumFractionDigits: abs >= 1 ? 2 : significant,
    maximumFractionDigits: significant,
  });
}

export function formatQty(qty: string, decimals: number): string {
  return Number(fromUnits(qty, decimals)).toLocaleString("en-US", { maximumFractionDigits: 6 });
}

const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" });
const RELATIVE_STEPS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
  ["second", 1],
];

export function timeAgo(iso: string, now = Date.now()): string {
  const seconds = Math.round((new Date(iso).getTime() - now) / 1000);
  const [unit, size] = RELATIVE_STEPS.find(([, s]) => Math.abs(seconds) >= s) ?? ["second", 1];
  return relative.format(Math.round(seconds / size), unit);
}

// h-tokens mirror an underlying market: hNVDA → NVDA.
export const bareSymbol = (symbol: string) => symbol.replace(/^h(?=[A-Z])/, "");

export function shortId(id: string, keep = 6): string {
  return id.length <= keep * 2 + 1 ? id : `${id.slice(0, keep)}…${id.slice(-4)}`;
}

export function formatCountdown(ms: number): string {
  if (ms <= 0) return "expired";
  const total = Math.floor(ms / 1000);
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}
