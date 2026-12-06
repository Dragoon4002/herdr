"use client";

import { useState } from "react";
import type { Tick } from "@/lib/api/types";
import { useSSE } from "./use-sse";

export interface LiveTick {
  px: string;
  dir: "up" | "down" | "flat";
  ts: string;
}

export function useTicks(assets: string[]): Record<string, LiveTick> {
  const [ticks, setTicks] = useState<Record<string, LiveTick>>({});
  const channels = assets.map((a) => `tick.*.${a}`).join(",");

  useSSE("marketdata", assets.length ? `/stream?channels=${encodeURIComponent(channels)}` : null, (m) => {
    if (m.event !== "tick") return;
    const tick = JSON.parse(m.data) as Tick;
    setTicks((prev) => {
      const before = prev[tick.asset] ? Number(prev[tick.asset].px) : Number(tick.px);
      const now = Number(tick.px);
      const dir = now > before ? "up" : now < before ? "down" : "flat";
      return { ...prev, [tick.asset]: { px: tick.px, dir, ts: tick.ts } };
    });
  });

  return ticks;
}
