"use client";

import { AssetView } from "@/components/markets/asset-view";
import { FALLBACK_PARAM, useRouteParam } from "@/hooks/use-route-param";

export function AssetPage() {
  const asset = useRouteParam().toUpperCase();
  if (!asset || asset === FALLBACK_PARAM) return null;
  return <AssetView key={asset} asset={asset} />;
}
