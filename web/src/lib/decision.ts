import type { AnalystReport, DebateTurn, Decision, DecisionWire, Forecast, RiskResult, Verdict } from "./api/types";

const titled = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
export const MANUAL_ORDER = "manual_order";
const isManual = (w: DecisionWire) => w.trigger.type === MANUAL_ORDER;

function reports(w: DecisionWire): AnalystReport[] {
  const r = w.reports ?? {};
  if (!r.analysts && r.reason) return [{ analyst: "Forecast filter", summary: r.reason }];
  return Object.entries(r.analysts ?? {}).map(([name, summary]) => ({ analyst: titled(name), summary }));
}

// The stored run keeps each stage separately; the page reads them as one ordered transcript.
function debate(w: DecisionWire): DebateTurn[] {
  const r = w.reports ?? {};
  if (isManual(w)) return r.pm?.rationale ? [{ speaker: "Manager", round: 0, text: r.pm.rationale }] : [];
  const turns: DebateTurn[] = (w.debate ?? []).map((t) => ({ speaker: titled(t.side), round: t.round, text: t.text }));
  const last = turns.reduce((n, t) => Math.max(n, t.round), 0);
  if (r.trader) turns.push({ speaker: "Trader", round: last + 1, text: r.trader });
  for (const [name, text] of Object.entries(r.risk_team ?? {})) turns.push({ speaker: `${titled(name)} risk`, round: last + 1, text });
  if (r.pm?.rationale) turns.push({ speaker: "Portfolio manager", round: last + 2, text: r.pm.rationale });
  return turns;
}

function risk(w: DecisionWire): RiskResult | null {
  const r = w.risk_result;
  if (!r) return null;
  if (r.error) return { passed: false, reason: r.error, checks: [] };
  if (!r.risk) return null;
  const checks = (r.risk.checks ?? []).map((c) => ({ name: c.name, passed: c.passed, detail: c.reason }));
  return { passed: r.risk.passed, failed_check: r.risk.failed_check, reason: r.risk.reason, checks };
}

function verdict(w: DecisionWire): Verdict {
  const pm = w.reports?.pm;
  const pUp = w.action?.p_up ? Number(w.action.p_up) : w.reports?.forecast?.p_up;
  return {
    asset: w.asset,
    verdict: w.verdict ?? "Hold",
    confidence: pm?.confidence ?? 0,
    p_up: pUp ?? null,
    stop: w.action?.stop ?? pm?.stop ?? "",
    target: w.action?.target ?? pm?.target ?? "",
    legends: w.legends ?? [],
    bull_summary: pm?.bull_summary ?? "",
    bear_summary: pm?.bear_summary ?? "",
    decision_id: w.id,
    ...(isManual(w) ? { manual: true, size_usd: pm?.size_usd } : {}),
  };
}

function state(w: DecisionWire): Decision["state"] {
  if (w.verdict === "Failed") return "failed";
  return w.verdict == null && !w.reports ? "running" : "done";
}

export function toDecision(w: DecisionWire): Decision {
  return {
    id: w.id,
    state: state(w),
    trigger: { type: w.trigger.type ?? w.trigger.source ?? "unknown", ...(w.trigger.event_id ? { event_id: w.trigger.event_id } : {}) },
    reports: reports(w),
    debate: debate(w),
    legends: w.legends ?? [],
    verdict: verdict(w),
    action: w.action,
    risk_result: risk(w),
    hcs: w.hcs ?? [],
    // A forecast without bands (filter-only runs) has nothing to chart.
    forecast: w.reports?.forecast?.end_p50 ? (w.reports.forecast as Forecast) : undefined,
  };
}
