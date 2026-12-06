"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import { useEffect, useState, type ReactNode } from "react";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { ApiError } from "@/lib/api/client";

const MOCKS_ENABLED = process.env.NEXT_PUBLIC_API_MOCKS === "1";
const NO_RETRY_STATUSES = new Set([400, 401, 403, 404, 422]);

function makeClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        refetchOnWindowFocus: false,
        retry: (count, err) => !(err instanceof ApiError && NO_RETRY_STATUSES.has(err.status)) && count < 2,
      },
    },
  });
}

function useMockWorker() {
  const [ready, setReady] = useState(!MOCKS_ENABLED);
  useEffect(() => {
    if (!MOCKS_ENABLED) return;
    import("@/mocks/browser").then(({ startMockWorker }) => startMockWorker()).then(() => setReady(true));
  }, []);
  return ready;
}

export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(makeClient);
  const ready = useMockWorker();

  return (
    <QueryClientProvider client={client}>
      <MotionConfig reducedMotion="user">
        <TooltipProvider delayDuration={250}>
          {ready ? children : <div role="status" aria-live="polite" className="sr-only">Starting demo data…</div>}
          <Toaster />
        </TooltipProvider>
      </MotionConfig>
    </QueryClientProvider>
  );
}
