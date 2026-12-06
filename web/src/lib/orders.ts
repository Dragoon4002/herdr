import type { Order, OrderWire } from "./api/types";

export const toOrder = (o: OrderWire): Order => ({
  id: String(o.id),
  mode: o.mode,
  status: o.status,
  created_at: o.created_at,
  tx_id: o.venue_ref ?? undefined,
  action: {
    type: o.type,
    venue: o.venue,
    asset_in: o.asset_in,
    asset_out: o.asset_out,
    amount: o.amount,
    decimals: o.decimals,
    source: o.source,
    ...(o.price ? { price: o.price } : {}),
    ...(o.decision_id ? { decision_id: o.decision_id } : {}),
  },
});
