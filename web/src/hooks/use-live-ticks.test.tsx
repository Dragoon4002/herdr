import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { keys } from "@/lib/api/queries";
import type { Fund, HToken, Portfolio, Price } from "@/lib/api/types";
import { HTOKENS, PORTFOLIO, makeFund } from "@/mocks/fixtures";
import { server } from "@/mocks/server";
import { useLiveTicks, withPositionPrice } from "./use-live-ticks";

const tick = (asset: string, px: string) => `event: tick\ndata: ${JSON.stringify({ asset, venue: "hyperliquid", px, ts: "2026-01-01T00:00:00Z", src: "ws" })}\n\n`;

function setup() {
  const client = new QueryClient();
  client.setQueryData<HToken[]>(["htokens"], HTOKENS);
  client.setQueryData<Portfolio>([...keys.portfolio, undefined], PORTFOLIO);
  client.setQueryData<Fund>(keys.fund, makeFund("Alpha", "ALP"));
  client.setQueryData<Price>(["price", "BTC"], { asset: "BTC", venue: "binance", px: "1", ts: "", source: "binance", stale: true });
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  return { client, wrapper };
}

describe("useLiveTicks", () => {
  it("writes each tick into price, htokens, portfolio and fund caches", async () => {
    const body = tick("hBTC", "50000") + tick("NVDA", "200");
    server.use(http.get("*/api/marketdata/stream", () => new HttpResponse(body, { headers: { "content-type": "text/event-stream" } })));
    const { client, wrapper } = setup();
    renderHook(() => useLiveTicks(), { wrapper });

    await waitFor(() => expect(client.getQueryData<Price>(["price", "hBTC"])?.px).toBe("50000"));
    expect(client.getQueryData<Price>(["price", "BTC"])).toMatchObject({ px: "50000", stale: false });
    expect(client.getQueryData<HToken[]>(["htokens"])?.find((t) => t.symbol === "hBTC")?.price).toBe("50000");
    expect(client.getQueryData<Fund>(keys.fund)?.holdings.find((h) => h.symbol === "hBTC")?.valueUsd).toBe(String(0.041 * 50000));
    const nvda = client.getQueryData<Portfolio>([...keys.portfolio, undefined])?.positions.find((p) => p.asset === "NVDA");
    expect(nvda).toMatchObject({ px: "200" });
  });

  it("moves equity by the position revaluation only", () => {
    const next = withPositionPrice(PORTFOLIO, { asset: "NVDA", venue: "x", px: "194.62", ts: "", src: "ws" });
    expect(Number(next?.equity)).toBeCloseTo(Number(PORTFOLIO.equity) + 5 * 10);
    expect(Number(next?.positions[1].pnl)).toBeCloseTo(5 * (194.62 - 179.1));
    expect(withPositionPrice(PORTFOLIO, { asset: "DOGE", venue: "x", px: "1", ts: "", src: "ws" })).toBe(PORTFOLIO);
  });
});
