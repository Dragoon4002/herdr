import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { goToLogin } from "@/lib/session";
import { server } from "@/mocks/server";
import { useChat } from "./use-chat";

const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={new QueryClient()}>{children}</QueryClientProvider>;

vi.mock("@/lib/session", async (load) => ({ ...(await load<typeof import("@/lib/session")>()), goToLogin: vi.fn() }));

describe("useChat", () => {
  it("streams tokens, tool calls and a verdict into one assistant turn", async () => {
    const { result } = renderHook(() => useChat(), { wrapper });
    await act(() => result.current.send("How does NVDA look?"));
    await waitFor(() => expect(result.current.isStreaming).toBe(false));

    const [user, assistant] = result.current.turns;
    expect(user).toMatchObject({ role: "user", text: "How does NVDA look?" });
    expect(assistant.role).toBe("assistant");
    expect(assistant.text).toMatch(/committee looked at NVDA/);
    expect(assistant.tools.map((t) => t.name)).toEqual(["snapshot", "forecast", "committee"]);
    expect(assistant.verdict?.verdict).toBe("Overweight");
  });

  it("attaches a proposal for an action request", async () => {
    const { result } = renderHook(() => useChat(), { wrapper });
    await act(() => result.current.send("Buy $20 HBAR"));
    await waitFor(() => expect(result.current.turns[1]?.proposal).toBeDefined());
    expect(result.current.turns[1].proposal?.action.asset_out).toBe("HBAR");
  });

  it("surfaces stream errors on the turn", async () => {
    server.use(http.post("*/api/orchestrator/chat", () => HttpResponse.json({ error: { code: "llm_unavailable", message: "No AI model is connected." } }, { status: 503 })));
    const { result } = renderHook(() => useChat(), { wrapper });
    await act(() => result.current.send("hi"));
    await waitFor(() => expect(result.current.turns[1]?.error).toBe("No AI model is connected."));
    expect(result.current.isStreaming).toBe(false);
  });

  it("sends an expired session to login", async () => {
    server.use(http.post("*/api/orchestrator/chat", () => HttpResponse.json({ error: { code: "unauthenticated", message: "Sign in" } }, { status: 401 })));
    const { result } = renderHook(() => useChat(), { wrapper });
    await act(() => result.current.send("hi"));
    expect(goToLogin).toHaveBeenCalled();
  });

  it("aborts the stream when the chat unmounts", async () => {
    let aborted = false;
    server.use(
      http.post("*/api/orchestrator/chat", ({ request }) => {
        request.signal.addEventListener("abort", () => (aborted = true));
        return new HttpResponse(new ReadableStream({ start() {} }), { headers: { "content-type": "text/event-stream" } });
      }),
    );
    const { result, unmount } = renderHook(() => useChat(), { wrapper });
    act(() => void result.current.send("hi"));
    await waitFor(() => expect(result.current.isStreaming).toBe(true));
    unmount();
    await waitFor(() => expect(aborted).toBe(true));
  });

  it("skips malformed frames", async () => {
    const body = "event: token\ndata: {oops\n\nevent: token\ndata: {\"text\":\"ok\"}\n\nevent: done\ndata: {\"session_id\":\"s\"}\n\n";
    server.use(http.post("*/api/orchestrator/chat", () => new HttpResponse(body, { headers: { "content-type": "text/event-stream" } })));
    const { result } = renderHook(() => useChat(), { wrapper });
    await act(() => result.current.send("hi"));
    await waitFor(() => expect(result.current.isStreaming).toBe(false));
    expect(result.current.turns[1].text).toBe("ok");
    expect(result.current.turns[1].error).toBeUndefined();
  });
});
