import type { Action } from "@/lib/api/types";
import { formatPrice, fromUnits } from "@/lib/format";

const VENUE_LABEL: Record<Action["venue"], string> = {
  saucerswap: "SaucerSwap",
  saucerswap_orderbook: "SaucerSwap order book",
  sodax: "SODAX",
};

export const venueLabel = (v: Action["venue"]) => VENUE_LABEL[v] ?? v;

export function describeAction(a: Action): string {
  const amount = fromUnits(a.amount, a.decimals);
  const spend = a.asset_in === "USDC" ? `$${amount}` : `${amount} ${a.asset_in}`;
  if (a.type === "limit_place") return `Limit buy ${a.asset_out} with ${spend} at ${a.price}`;
  if (a.type === "limit_cancel") return `Cancel limit on ${a.asset_out}`;
  return `Buy ${a.asset_out} with ${spend}`;
}

export function ActionFacts({ action }: { action: Action }) {
  const facts: [string, string][] = [
    ["Spend", `${fromUnits(action.amount, action.decimals)} ${action.asset_in}`],
    ["Receive", action.asset_out],
    ["Venue", venueLabel(action.venue)],
  ];
  if (action.price) facts.push(["Limit", formatPrice(action.price)]);
  if (action.stop) facts.push(["Stop", formatPrice(action.stop)]);
  if (action.target) facts.push(["Target", formatPrice(action.target)]);
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-2 text-sm sm:grid-cols-3">
      {facts.map(([k, v]) => (
        <div key={k} className="min-w-0">
          <dt className="text-xs text-muted-foreground">{k}</dt>
          <dd className="num truncate font-medium">{v}</dd>
        </div>
      ))}
    </dl>
  );
}
