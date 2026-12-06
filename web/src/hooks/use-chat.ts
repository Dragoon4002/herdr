"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import { keys, useChatHistory } from "@/lib/api/queries";
import { apiStream, errorMessage } from "@/lib/api/client";
import type { ChatEvent, ChatProposal, ToolCall, Verdict } from "@/lib/api/types";
import { goToLogin, isSessionExpired } from "@/lib/session";
import { turnsFromHistory } from "@/lib/chat-history";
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
      // The done event carries no args; keep the ones from the running event so charts know the asset.
      const prev = turn.tools.find((t) => t.id === e.data.id);
      const others = turn.tools.filter((t) => t.id !== e.data.id);
      return { ...turn, tools: [...others, { ...prev, ...e.data, args: e.data.args ?? prev?.args }] };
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

// A stored session replays as history; new messages append after it and continue the same session.
export function useChat(resume?: string) {
  const qc = useQueryClient();
  const history = useChatHistory(resume);
  const [live, setTurns] = useState<ChatTurn[]>([]);
  const [isStreaming, setStreaming] = useState(false);
  const sessionId = useRef<string | undefined>(resume);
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
        qc.invalidateQueries({ queryKey: keys.chats, exact: true });
      }
    },
    [updateLast, qc],
  );

  const stop = useCallback(() => {
    abort.current?.abort();
    setStreaming(false);
    // Aborting drops the tool results still in flight, so their spinners would never end.
    updateLast((t) => ({ ...t, tools: t.tools.map((tool) => (tool.status === "running" ? { ...tool, status: "stopped" as const } : tool)) }));
  }, [updateLast]);

  const turns: ChatTurn[] = [...turnsFromHistory(history.data ?? []), ...live];
  return { turns, isStreaming, send, stop, loading: history.isLoading };
}
