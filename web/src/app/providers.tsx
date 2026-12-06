"use client";

import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import dynamic from "next/dynamic";
import { useState, type ReactNode } from "react";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { ApiError } from "@/lib/api/client";

const MOCKS_ENABLED = process.env.NEXT_PUBLIC_API_MOCKS === "1";
const NO_RETRY_STATUSES = new Set([400, 401, 403, 404, 422]);

const UNAUTHENTICATED = 401;
const NO_LOGIN_ROUTES = ["/login", "/setup"];
export const RETURN_TO_KEY = "herdr.return_to";

function redirectToLogin(err: unknown) {
  if (!(err instanceof ApiError) || err.status !== UNAUTHENTICATED) return;
  const { pathname } = window.location;
  if (NO_LOGIN_ROUTES.some((r) => pathname.startsWith(r))) return;
  sessionStorage.setItem(RETURN_TO_KEY, pathname);
  // Hard navigation drops every cached query that belonged to the expired session.
  // eslint-disable-next-line @next/next/no-location-assign-relative-destination
  window.location.href = "/login";
}

function makeClient() {
  return new QueryClient({
    queryCache: new QueryCache({ onError: redirectToLogin }),
    mutationCache: new MutationCache({ onError: redirectToLogin }),
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        refetchOnWindowFocus: false,
        retry: (count, err) => !(err instanceof ApiError && NO_RETRY_STATUSES.has(err.status)) && count < 2,
      },
    },
  });
}

// ssr:false keeps msw/browser (no node export) out of the prerender pass.
const MockGate = dynamic(() => import("@/mocks/browser"), { ssr: false });

export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(makeClient);

  return (
    <QueryClientProvider client={client}>
      <MotionConfig reducedMotion="user">
        <TooltipProvider delayDuration={250}>
          {MOCKS_ENABLED ? <MockGate>{children}</MockGate> : children}
          <Toaster />
        </TooltipProvider>
      </MotionConfig>
    </QueryClientProvider>
  );
}
