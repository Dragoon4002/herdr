import { useState } from "react";
import type { LiveTick } from "@/hooks/use-ticks";
import { formatPrice } from "@/lib/format";
import { cn } from "@/lib/utils";

export function LivePrice({ fallback, tick, className }: { fallback?: string; tick?: LiveTick; className?: string }) {
  const px = tick?.px ?? fallback;
  if (!px) return <span className={cn("text-muted-foreground", className)}>—</span>;
  return (
    <Flash value={Number(px)} className={className}>
      {formatPrice(px)}
    </Flash>
  );
}

// Only the digits that changed light up; the unchanged prefix stays still so the number reads steadily.
export function Flash({ value, children, className }: { value: number; children: string; className?: string }) {
  const [prev, setPrev] = useState({ value, text: children });
  const [change, setChange] = useState<{ at: number; up: boolean } | null>(null);
  if (children !== prev.text) {
    setChange({ at: commonPrefix(prev.text, children), up: value >= prev.value });
    setPrev({ value, text: children });
  }
  if (!change) return <span className={cn("num", className)}>{children}</span>;
  return (
    <span className={cn("num", className)}>
      {children.slice(0, change.at)}
      <span key={children} className={change.up ? "tick-up" : "tick-down"}>
        {children.slice(change.at)}
      </span>
    </span>
  );
}

function commonPrefix(a: string, b: string): number {
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  return i;
}
