"use client";

import { setupWorker } from "msw/browser";
import { useEffect, useState, type ReactNode } from "react";
import { handlers } from "./handlers";

const worker = setupWorker(...handlers);
let starting: Promise<unknown> | null = null;

export default function MockGate({ children }: { children: ReactNode }) {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    starting ??= worker.start({ onUnhandledFrame: "bypass", quiet: true });
    starting.then(() => setReady(true));
  }, []);
  return ready ? children : <div role="status" className="sr-only">Starting demo data…</div>;
}
