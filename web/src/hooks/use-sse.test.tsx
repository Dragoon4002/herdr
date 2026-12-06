import { renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { afterEach, describe, expect, it, vi } from "vitest";
import { server } from "@/mocks/server";
import { goToLogin } from "@/lib/session";
import { useSSE } from "./use-sse";

vi.mock("@/lib/session", async (load) => ({ ...(await load<typeof import("@/lib/session")>()), goToLogin: vi.fn() }));

const STREAM = "*/api/marketdata/test-stream";

afterEach(() => vi.mocked(goToLogin).mockClear());

describe("useSSE", () => {
  it("skips a frame its handler can't parse and keeps reading", async () => {
    const body = "event: tick\ndata: {broken\n\nevent: tick\ndata: {\"px\":\"1\"}\n\n";
    server.use(http.get(STREAM, () => new HttpResponse(body, { headers: { "content-type": "text/event-stream" } })));
    const seen: unknown[] = [];
    renderHook(() => useSSE("marketdata", "/test-stream", (m) => seen.push(JSON.parse(m.data))));
    await waitFor(() => expect(seen).toEqual([{ px: "1" }]));
  });

  it("sends an expired session to login instead of retrying", async () => {
    const hits = vi.fn();
    server.use(
      http.get(STREAM, () => {
        hits();
        return HttpResponse.json({ error: { code: "unauthenticated", message: "Sign in" } }, { status: 401 });
      }),
    );
    const { result } = renderHook(() => useSSE("marketdata", "/test-stream", () => {}));
    await waitFor(() => expect(goToLogin).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 1_200));
    expect(hits).toHaveBeenCalledTimes(1);
    expect(result.current).not.toBe("retrying");
  });
});
