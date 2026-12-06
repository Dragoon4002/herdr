"use client";

import { DecisionDetail } from "@/components/decisions/decision-detail";
import { FALLBACK_PARAM, useRouteParam } from "@/hooks/use-route-param";

export function DecisionPage() {
  const id = useRouteParam();
  if (!id || id === FALLBACK_PARAM) return null;
  return <DecisionDetail key={id} id={id} />;
}
