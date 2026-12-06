"use client";

import { useQueryClient, type QueryKey } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";
import { keys } from "@/lib/api/queries";
import type { HerdrEvent } from "@/lib/api/types";
import { PROGRESS_EVENT } from "@/lib/committee";
import { describeEvent, isFeedEvent } from "@/lib/events";
import { useSSE } from "./use-sse";

const INVALIDATES: Record<string, QueryKey[]> = {
  "order.filled": [keys.orders, keys.portfolio, keys.decisions],
  "order.failed": [keys.orders],
  "order.stale": [keys.orders],
  "position.changed": [keys.portfolio],
  "approval.pending": [keys.approvals],
  "approval.timeout": [keys.approvals],
  "mode.changed": [keys.mode, keys.portfolio],
  "limits.changed": [keys.limits],
  "risk.breach": [keys.mode, keys.decisions],
  "fund.trade": [keys.fund],
  "fund.settled": [keys.fund],
  "fund.created": [keys.fund],
};

const ENDS_RUN = new Set(["verdict", "failed"]);

const TOASTED = new Set(["fund.trade", "fund.settled", "order.filled","approval.pending", "risk.breach", "llm.unavailable", "llm.budget_exhausted", "monitor.fired"]);

export function useLiveEvents() {
  const qc = useQueryClient();
  const [unread, setUnread] = useState(0);

  const status = useSSE("marketdata", "/events/stream", (m) => {
    const event = JSON.parse(m.data) as HerdrEvent;
    qc.setQueryData<HerdrEvent[]>(keys.events, (prev = []) => (prev.some((e) => e.id === event.id) ? prev : [event, ...prev]));
    INVALIDATES[event.type]?.forEach((queryKey) => qc.invalidateQueries({ queryKey }));
    if (event.type === PROGRESS_EVENT && ENDS_RUN.has(String(event.payload.stage))) qc.invalidateQueries({ queryKey: keys.decisions });
    if (!isFeedEvent(event)) return;
    setUnread((n) => n + 1);
    if (!TOASTED.has(event.type)) return;
    const { title } = describeEvent(event);
    if (event.severity === "critical") toast.error(title);
    else if (event.severity === "warn") toast.warning(title);
    else toast(title);
  });

  return { status, unread, markRead: () => setUnread(0) };
}
