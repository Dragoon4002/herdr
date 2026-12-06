import type { HerdrEvent } from "./api/types";

export interface EventDescription {
  title: string;
  href?: string;
}

const str = (v: unknown) => (v === undefined || v === null ? "" : String(v));
export const humanize = (key: string) => key.replaceAll("_", " ");

type Describer = (p: Record<string, unknown>) => EventDescription;

const DESCRIBERS: Record<string, Describer> = {
  "monitor.fired": (p) => ({ title: `Monitor fired on ${str(p.asset)}: ${str(p.condition)}` }),
  "strategy.signal": (p) => ({ title: `Strategy signal: ${str(p.side)} ${str(p.asset)}`, href: "/strategies" }),
  "schedule.tick": () => ({ title: "Scheduled check ran" }),
  "risk.breach": (p) =>
    p.check === "paused"
      ? { title: `Kill switch: trading paused, ${str(p.cancelled ?? 0)} orders cancelled` }
      : { title: `Risk gate blocked ${str(p.asset)}: ${humanize(str(p.check))}`, href: p.decision_id ? `/decisions/${str(p.decision_id)}` : undefined },
  "approval.pending": (p) => ({ title: `${str(p.asset)} trade needs your approval`, href: "/approvals" }),
  "approval.timeout": (p) => ({ title: `Approval for ${str(p.asset)} expired`, href: "/approvals" }),
  "order.filled": (p) => ({ title: `Filled ${str(p.asset)} at ${str(p.px)}`, href: p.decision_id ? `/decisions/${str(p.decision_id)}` : "/orders" }),
  "order.failed": (p) => ({ title: `Order for ${str(p.asset)} failed`, href: "/orders" }),
  "order.stale": (p) => ({ title: `Limit order on ${str(p.asset)} is stale`, href: "/orders" }),
  "position.changed": (p) => ({ title: `${str(p.asset)} position changed`, href: "/portfolio" }),
  "mode.changed": (p) => ({ title: `Mode switched to ${str(p.mode)}` }),
  "limits.changed": () => ({ title: "Limits changed", href: "/limits" }),
  "data.stale": (p) => ({ title: `${str(p.asset)} price on ${str(p.venue)} is stale` }),
  "data.divergence": (p) => ({ title: `${str(p.asset)} prices disagree across venues` }),
  "sodax.pair_status_changed": (p) => ({ title: `SODAX ${str(p.pair)} is now ${str(p.status)}` }),
  "forecast.unavailable": () => ({ title: "Forecast model unavailable; filter is off" }),
  "llm.unavailable": () => ({ title: "AI model unreachable; committee paused", href: "/settings" }),
  "llm.budget_exhausted": () => ({ title: "Daily AI token budget used up", href: "/settings" }),
  "fund.trade": (p) => ({ title: `Fund swapped ${str(p.amountIn)} ${str(p.in)} for ${str(p.amountOut)} ${str(p.out)}`, href: "/fund" }),
  "fund.settled": (p) => ({ title: `Fund settled: ${str(p.deposits ?? 0)} deposits, ${str(p.redemptions ?? 0)} redemptions`, href: "/fund" }),
  "fund.created": (p) => ({ title: `Fund ${str(p.name)} (${str(p.symbol)}) deployed`, href: "/fund" }),
  "agent.call":(p) => ({ title: `Connected agent ${str(p.client)} called ${str(p.tool)}` }),
  "committee.progress": (p) => {
    const href = `/decisions/${str(p.decision_id)}`;
    if (p.stage === "verdict") return { title: `Committee verdict on ${str(p.asset)}: ${str(p.summary)}`, href };
    if (p.stage === "failed") return { title: `Committee run on ${str(p.asset)} failed`, href };
    return { title: `Committee convened on ${str(p.asset)}`, href };
  },
};

// Per-agent committee steps live on the decision page; the feed keeps only a run's start and end.
export const isFeedEvent = (e: HerdrEvent) => e.type !== "committee.progress" || ["start", "verdict", "failed"].includes(String(e.payload.stage));

export function describeEvent(e: HerdrEvent): EventDescription {
  return DESCRIBERS[e.type]?.(e.payload) ?? { title: e.type };
}
