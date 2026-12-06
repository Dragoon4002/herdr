import { useState, type ReactNode } from "react";
import type { LiveTick } from "@/hooks/use-ticks";
import { formatPrice } from "@/lib/format";
import { cn } from "@/lib/utils";

export function LivePrice({ fallback, tick, className }: { fallback?: string; tick?: LiveTick; className?: string }) {
  const px = tick?.px ?? fallback;
  if (!px) return <span className={cn("text-muted-foreground", className)}>—</span>;
  if (!tick) return <Flash value={Number(px)} className={className}>{formatPrice(px)}</Flash>;
  return (
    <span
      key={tick?.ts}
      className={cn("num rounded px-1 -mx-1", tick?.dir === "up" && "flash-up", tick?.dir === "down" && "flash-down", className)}
    >
      {formatPrice(px)}
    </span>
  );
}

// Remembers the previous value in state so the flash direction is known during render.
export function Flash({ value, children, className }: { value: number; children: ReactNode; className?: string }) {
  const [prev, setPrev] = useState(value);
  const [dir, setDir] = useState<"up" | "down" | null>(null);
  if (value !== prev) {
    setDir(value > prev ? "up" : "down");
    setPrev(value);
  }
  return (
    <span key={value} className={cn("num -mx-1 rounded px-1", dir === "up" && "flash-up", dir === "down" && "flash-down", className)}>
      {children}
    </span>
  );
}
