import type { StrategySpec } from "./api/types";

const OPERATORS: Record<string, string> = {
  lt: "<",
  lte: "≤",
  gt: ">",
  gte: "≥",
  eq: "=",
  cross_above: "crosses above",
  cross_below: "crosses below",
};

export function describeCondition(cond: unknown): string {
  if (cond && typeof cond === "object" && !Array.isArray(cond)) {
    const [op, args] = Object.entries(cond)[0] ?? [];
    if (op && OPERATORS[op] && Array.isArray(args) && args.length === 2) return `${args[0]} ${OPERATORS[op]} ${args[1]}`;
  }
  return JSON.stringify(cond);
}

export function describeGroup(group: Record<string, unknown>): { joiner: string; items: string[] } {
  const key = "all" in group ? "all" : "any";
  const list = Array.isArray(group[key]) ? (group[key] as unknown[]) : [];
  return { joiner: `${key} of`, items: list.map(describeCondition) };
}

export function parseSpecJson(text: string): { ok: true; spec: StrategySpec } | { ok: false; error: string } {
  try {
    const value: unknown = JSON.parse(text);
    if (!value || typeof value !== "object" || Array.isArray(value)) return { ok: false, error: "The spec must be a JSON object." };
    return { ok: true, spec: value as StrategySpec };
  } catch (err) {
    return { ok: false, error: `Invalid JSON: ${(err as Error).message}` };
  }
}
