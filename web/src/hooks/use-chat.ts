"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiStream, errorMessage } from "@/lib/api/client";
import type { ChatEvent, ChatProposal, ToolCall, Verdict } from "@/lib/api/types";
import { goToLogin, isSessionExpired } from "@/lib/session";
import { readSSE } from "@/lib/sse";

export interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  text: string;
  tools: ToolCall[];
  verdict?: Verdict;
  proposal?: ChatProposal;
  error?: string;
}

const newTurn = (role: ChatTurn["role"], text = ""): ChatTurn => ({ id: crypto.randomUUID(), role, text, tools: [] });

function applyEvent(turn: ChatTurn, e: ChatEvent): ChatTurn {
  switch (e.event) {
    case "token":
      return { ...turn, text: turn.text + e.data.text };
    case "tool_call": {
      const others = turn.tools.filter((t) => t.id !== e.data.id);
      return { ...turn, tools: [...others, e.data] };
    }
    case "verdict":
      return { ...turn, verdict: e.data };
    case "proposal":
      return { ...turn, proposal: e.data };
    case "error":
      return { ...turn, error: e.data.message };
    default:
      return turn;
  }
}

function parseEvent(event: string, data: string): ChatEvent | null {
  try {
    return { event, data: JSON.parse(data) } as ChatEvent;
  } catch {
    return null;
  }
}

export function useChat() {
  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [isStreaming, setStreaming] = useState(false);
  const sessionId = useRef<string | undefined>(undefined);
  const abort = useRef<AbortController | null>(null);

  useEffect(() => () => abort.current?.abort(), []);

  const updateLast = useCallback((fn: (t: ChatTurn) => ChatTurn) => {
    setTurns((prev) => [...prev.slice(0, -1), fn(prev[prev.length - 1])]);
  }, []);

  const send = useCallback(
    async (message: string) => {
      abort.current?.abort();
      const controller = new AbortController();
      abort.current = controller;
      setTurns((prev) => [...prev, newTurn("user", message), newTurn("assistant")]);
      setStreaming(true);
      try {
        const res = await apiStream("orchestrator", "/chat", { body: { session_id: sessionId.current, message }, signal: controller.signal });
        await readSSE(
          res,
          (m) => {
            const e = parseEvent(m.event, m.data);
            if (!e) return;
            if (e.event === "done") sessionId.current = e.data.session_id;
            updateLast((t) => applyEvent(t, e));
          },
          controller.signal,
        );
      } catch (err) {
        if (isSessionExpired(err)) return goToLogin();
        if (!controller.signal.aborted) updateLast((t) => ({ ...t, error: errorMessage(err) }));
      } finally {
        if (abort.current === controller) setStreaming(false);
      }
    },
    [updateLast],
  );

  const stop = useCallback(() => {
    abort.current?.abort();
    setStreaming(false);
  }, []);

  return { turns, isStreaming, send, stop };
}
