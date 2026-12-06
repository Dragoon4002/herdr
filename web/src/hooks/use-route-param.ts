"use client";

import { usePathname } from "next/navigation";

export const FALLBACK_PARAM = "_";

// Static export serves one prerendered shell for unknown ids, so read the real segment from the URL.
export function useRouteParam(): string {
  const pathname = usePathname();
  const last = pathname.replace(/\/$/, "").split("/").pop() ?? "";
  return decodeURIComponent(last);
}
