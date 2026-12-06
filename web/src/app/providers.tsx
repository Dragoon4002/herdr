"use client";

import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import dynamic from "next/dynamic";
import { useState, type ReactNode } from "react";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { ApiError } from "@/lib/api/client";
import { handleApiError } from "@/lib/session";

const NO_RETRY_STATUSES = new Set([400, 401, 403, 404, 422]);

function makeClient() {
  return new QueryClient({
    queryCache: new QueryCache({ onError: handleApiError }),
    mutationCache: new MutationCache({ onError: handleApiError }),
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        refetchOnWindowFocus: false,
        retry: (count, err) => !(err instanceof ApiError && NO_RETRY_STATUSES.has(err.status)) && count < 2,
      },
    },
  });
}

// ssr:false keeps msw/browser (no node export) out of the prerender pass; the constant check drops it from prod bundles.
const MockGate = process.env.NEXT_PUBLIC_API_MOCKS === "1" ? dynamic(() => import("@/mocks/browser"), { ssr: false }) : null;

export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(makeClient);

  return (
    <QueryClientProvider client={client}>
      <MotionConfig reducedMotion="user">
        <TooltipProvider delayDuration={250}>
          {MockGate ? <MockGate>{children}</MockGate> : children}
          <Toaster />
        </TooltipProvider>
      </MotionConfig>
    </QueryClientProvider>
  );
}
