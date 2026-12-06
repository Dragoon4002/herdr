"use client";

import { useEffect, useRef, useState } from "react";
import { apiStream, type Service } from "@/lib/api/client";
import { goToLogin, isSessionExpired } from "@/lib/session";
import { readSSE, type SSEMessage } from "@/lib/sse";

const RETRY_BASE_MS = 1_000;
const RETRY_MAX_MS = 15_000;

function deliver(handle: (m: SSEMessage) => void, m: SSEMessage) {
  try {
    handle(m);
  } catch {
    // A malformed frame is dropped; the stream itself stays open.
  }
}

export type StreamStatus = "connecting" | "open" | "retrying";

export function useSSE(service: Service, path: string | null, onMessage: (m: SSEMessage) => void): StreamStatus {
  const [status, setStatus] = useState<StreamStatus>("connecting");
  const handler = useRef(onMessage);
  useEffect(() => {
    handler.current = onMessage;
  });

  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    let attempt = 0;
    let timer: ReturnType<typeof setTimeout>;

    const connect = async () => {
      try {
        const res = await apiStream(service, path, { signal: controller.signal });
        setStatus("open");
        attempt = 0;
        await readSSE(res, (m) => deliver(handler.current, m), controller.signal);
      } catch (err) {
        if (isSessionExpired(err)) return goToLogin();
      }
      if (controller.signal.aborted) return;
      setStatus("retrying");
      timer = setTimeout(connect, Math.min(RETRY_MAX_MS, RETRY_BASE_MS * 2 ** attempt++));
    };
    connect();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [service, path]);

  return status;
}
