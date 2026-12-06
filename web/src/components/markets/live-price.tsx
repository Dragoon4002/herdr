import type { LiveTick } from "@/hooks/use-ticks";
import { formatPrice } from "@/lib/format";
import { cn } from "@/lib/utils";

export function LivePrice({ fallback, tick, className }: { fallback?: string; tick?: LiveTick; className?: string }) {
  const px = tick?.px ?? fallback;
  if (!px) return <span className={cn("text-muted-foreground", className)}>—</span>;
  return (
    <span
      key={tick?.ts}
      className={cn("num rounded px-1 -mx-1", tick?.dir === "up" && "flash-up", tick?.dir === "down" && "flash-down", className)}
    >
      {formatPrice(px)}
    </span>
  );
}
