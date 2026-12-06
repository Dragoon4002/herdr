import { http, HttpResponse } from "msw";
import type {
  NetworkSettings,
  NetworkSettingsUpdate,
  Action,
  Approval,
  Backtest,
  ChatEvent,
  ForecastSettings,
  CreateFundInput,
  DecisionSummary,
  Fund,
  HerdrEvent,
  LlmConnectionInput,
  LlmModelsQuery,
  LlmRoleBinding,
  Mode,
  Order,
  Strategy,
  Wallet,
} from "@/lib/api/types";
import { isLoosening } from "@/lib/prefs";
import * as F from "./fixtures";

const clone = <T>(v: T): T => structuredClone(v);

function freshDb() {
  return {
    mode: { current: "paper" as Mode, paused: false },
    wallet: {
      account_id: "0.0.4821337",
      evm_address: "0x3f5ce5fbfe3e9af3971dd833d26ba9b5c936f0be",
      locked: false,
      created_via: "imported",
      balances: {
        HBAR: { amount: "4200000000000", decimals: 8 },
        USDC: { amount: "18400000", decimals: 6 },
      },
    } as Wallet,
    approvals: clone(F.APPROVALS),
    orders: clone(F.ORDERS),
    decisions: clone(F.DECISIONS),
    events: clone(F.EVENTS),
    strategies: clone(F.STRATEGIES),
    limits: clone(F.LIMITS),
    llm: clone(F.LLM_CONNECTIONS),
    roles: clone(F.LLM_ROLES),
    tokens: clone(F.AGENT_TOKENS),
    backtests: new Map<string, number>(),
    nextId: 2000,
    nextDecisionId: 44,
    setupRequired: false,
    executed: new Set<number>(),
    telegram: { configured: false, chat_id: null as string | null },
    decisionActions: new Map<number, Action>(),
    demoScriptPlayed: false,
    fund: null as Fund | null,
    investors: ["0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133"],
    network: { hedera_rpc: { url_masked: "https://mainnet.hashio.io/api", source: "default" }, sodax_key_set: false } as NetworkSettings,
    forecast: { backend: "builtin_cpu", url: "http://forecast:8090", token_set: false, preset: "balanced", paths: 30, max_context: 256, watchlist: ["HBAR", "NVDA", "SAUCE"], tf: "1h" } as ForecastSettings,
  };
}

export let db = freshDb();
export function resetMockDb() {
  db = freshDb();
}

let speed = 1;
export function setMockSpeed(multiplier: number) {
  speed = multiplier;
}
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms * speed));

const err = (status: number, code: string, message: string) => HttpResponse.json({ error: { code, message } }, { status });
const sse = (event: string, data: unknown) => `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`;

function sseResponse(write: (send: (event: string, data: unknown) => void, closed: () => boolean) => Promise<void>) {
  let isClosed = false;
  const stream = new ReadableStream<Uint8Array>({
    async start(controller) {
      const enc = new TextEncoder();
      await write(
        (event, data) => !isClosed && controller.enqueue(enc.encode(sse(event, data))),
        () => isClosed,
      );
      if (!isClosed) controller.close();
    },
    cancel() {
      isClosed = true;
    },
  });
  return new HttpResponse(stream, { headers: { "content-type": "text/event-stream", "cache-control": "no-cache" } });
}

function pushEvent(e: Omit<HerdrEvent, "id" | "ts">): HerdrEvent {
  const full = { ...e, id: db.nextId++, ts: new Date().toISOString() };
  db.events.unshift(full);
  return full;
}

const randomTx = () => `0x${Array.from({ length: 64 }, () => Math.floor(Math.random() * 16).toString(16)).join("")}`;

function investorTx(investor: string, allowed: boolean) {
  const tx_hash = `0x${(db.nextId++).toString(16).padStart(64, "0")}`;
  return { vault: db.fund?.vault, investor, allowed, tx_hash, tx_url: `https://hashscan.io/testnet/transaction/${tx_hash}` };
}

function settleFund(fund: Fund): string {
  const tx = randomTx();
  const deposit = Number(fund.pending.depositUsdc);
  const redeemUsd = Number(fund.pending.redeemShares) * Number(fund.sharePriceUsd);
  const cash = fund.holdings.find((h) => h.symbol === "hUSDC");
  if (cash) cash.balance = cash.valueUsd = (Number(cash.valueUsd) + deposit - redeemUsd).toFixed(2);
  const nav = fund.holdings.reduce((s, h) => s + Number(h.valueUsd), 0);
  fund.holdings.forEach((h) => (h.weight = Number(h.valueUsd) / nav));
  fund.navUsd = nav.toFixed(2);
  const settled = fund.pending.investors;
  fund.pending = { depositUsdc: "0", redeemShares: "0", investors: 0 };
  fund.lastSettle = { ts: new Date().toISOString(), tx };
  pushEvent({ source: "executor", type: "fund.settled", severity: "info", payload: { fund: fund.vault, nav: fund.navUsd, share: fund.sharePriceUsd, deposits: settled, redemptions: 0, tx }, cause_id: null, depth: 0 });
  return tx;
}

const usdOf = (a: Action) => Number(a.amount) / 10 ** a.decimals;

function propose(action: Action) {
  if (db.mode.paused) {
    return { result: "denied", risk: { passed: false, failed_check: "paused", reason: "Trading is paused by the kill switch.", checks: [{ name: "paused", passed: false }] } };
  }
  if (action.asset_out === "TSLA") {
    pushEvent({ source: "executor", type: "risk.breach", severity: "critical", payload: { check: "max_position", asset: "TSLA" }, cause_id: null, depth: 0 });
    return {
      result: "denied",
      risk: {
        passed: false,
        failed_check: "max_position",
        reason: "TSLA would be 24% of the portfolio; your max position is 20%.",
        checks: [
          { name: "stale_price", passed: true },
          { name: "risk_per_trade", passed: true },
          { name: "max_position", passed: false, detail: "24% > 20%" },
        ],
      },
    };
  }
  const checks = [
    { name: "stale_price", passed: true },
    { name: "risk_per_trade", passed: true },
    { name: "max_position", passed: true },
    { name: "daily_cap", passed: true },
  ];
  if (usdOf(action) > Number(db.limits.limits.approval_above_usd)) {
    const approval: Approval = {
      id: `apr_${db.nextId++}`,
      action,
      decision_id: action.decision_id ?? 0,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      reason: "Above your approval threshold.",
      risk: { passed: true, checks },
    };
    db.approvals.unshift(approval);
    pushEvent({ source: "executor", type: "approval.pending", severity: "warn", payload: { approval_id: approval.id, asset: action.asset_out }, cause_id: null, depth: 0 });
    return { result: "pending_approval", approval_id: approval.id, risk: { passed: true, checks } };
  }
  const order = fill(action);
  return { result: "executed", order_id: order.id, risk: { passed: true, checks } };
}

function fill(action: Action): Order {
  const order: Order = {
    id: String(db.nextId++),
    mode: db.mode.current,
    status: "filled",
    action,
    created_at: new Date().toISOString(),
    filled_px: String(F.PRICES[action.asset_out] ?? 1),
    tx_id: `0.0.4821337@${Math.floor(Date.now() / 1000)}.000`,
  };
  db.orders.unshift(order);
  pushEvent({ source: "executor", type: "order.filled", severity: "info", payload: { order_id: order.id, asset: action.asset_out, px: order.filled_px, decision_id: action.decision_id }, cause_id: null, depth: 1 });
  return order;
}

function registerDecision(asset: string, verdict: DecisionSummary["verdict"], action?: Action): number {
  const id = db.nextDecisionId++;
  db.decisions.unshift({ id, asset, verdict, source: "committee", created_at: new Date().toISOString(), mode: db.mode.current });
  if (action) db.decisionActions.set(id, { ...action, decision_id: id });
  return id;
}

function decisionAction(id: number): Action | null {
  const summary = db.decisions.find((d) => d.id === id);
  if (!summary) return null;
  return db.decisionActions.get(id) ?? F.makeDecision(summary).action;
}

function chatScript(message: string): { events: ChatEvent[]; pause: number } {
  const m = message.toLowerCase();
  const asset = ["nvda", "tsla", "aapl", "spy", "sauce"].find((a) => m.includes(a))?.toUpperCase() ?? "HBAR";
  const amount = /\$?(\d+(?:\.\d+)?)/.exec(m)?.[1];
  const tools: ChatEvent[] = [
    { event: "tool_call", data: { id: "t1", name: "snapshot", args: { asset }, status: "done" } },
    { event: "tool_call", data: { id: "t2", name: "forecast", args: { asset, horizon: 24 }, status: "done" } },
    { event: "tool_call", data: { id: "t3", name: "committee", args: { asset }, status: "done" } },
  ];
  const base = asset === "NVDA" ? F.NVDA_VERDICT : { ...F.HBAR_VERDICT, asset };
  if (/\b(buy|sell)\b/.test(m) && amount) {
    const isStock = F.STOCK_SYMBOLS.includes(asset);
    const action: Action = {
      type: isStock ? "stock_swap" : "swap",
      venue: isStock ? "sodax" : "saucerswap",
      asset_in: "USDC",
      asset_out: asset,
      amount: String(Math.round(Number(amount) * 1e6)),
      decimals: 6,
      source: "committee",
    };
    const decision_id = registerDecision(asset, "Buy", action);
    return {
      pause: 90,
      events: [
        ...tools,
        ...words(`The committee agrees with a small buy. $${amount} USDC into ${asset} on ${isStock ? "SODAX" : "SaucerSwap"}, quoted at ${F.PRICES[asset]}. Nothing moves until you press Execute, and the risk gate still checks it.`),
        { event: "verdict", data: { ...base, verdict: "Buy", decision_id } },
        { event: "proposal", data: { action: { ...action, decision_id }, summary: `Buy $${amount} of ${asset}`, decision_id } },
      ],
    };
  }
  const verdict = asset === "NVDA" ? base : { ...base, decision_id: registerDecision(asset, base.verdict) };
  return {
    pause: 90,
    events: [
      ...tools,
      ...words(
        `The committee looked at ${asset}. Kronos puts the odds of a higher close in 24h at ${Math.round((verdict.p_up ?? 0) * 100)}%, analysts lean constructive, and the bear case is mostly about price, not the business. Verdict below.`,
      ),
      { event: "verdict", data: verdict },
    ],
  };
}

function words(text: string): ChatEvent[] {
  return text.split(/(?<= )/).map((w) => ({ event: "token", data: { text: w } }));
}

const strategyFromEnglish = (prompt: string): Strategy["spec"] => ({
  assets: [/nvda/i.test(prompt) ? "NVDA" : "HBAR"],
  venue: /nvda/i.test(prompt) ? "sodax" : "saucerswap",
  timeframe: "1h",
  indicators: { rsi: { type: "rsi", params: { period: 14 } }, ema: { type: "ema", params: { period: 50 } } },
  entry: { all: [{ lt: ["rsi", 30] }, { gt: ["close", "ema"] }] },
  exit: { any: [{ gt: ["rsi", 65] }], stop: "3%", target: "6%" },
  sizing: { type: "risk_pct", value: 1 },
  filters: { forecast_p_up_gte: 0.6 },
  require_committee: false,
});

function equityCurve(): [string, number][] {
  return F.makeCandles("EQUITY", 180).map((c, i) => [c.ts, 10_000 * (1 + i * 0.0009) * (Number(c.c) / Number(F.makeCandles("EQUITY", 180)[0].c)) ** 0.3]);
}

const api = (path: string) => `*/api${path}`;

const maskUrl = (url: string) => url.replace(/([/=])([A-Za-z0-9_-]{6})[A-Za-z0-9_-]{6,}/g, "$1$2…");

// Stands in for the HttpOnly session cookie; survives reloads like a real cookie would.
export const MOCK_SESSION_KEY = "herdr.mock.session";
const PUBLIC_PATHS = ["/api/orchestrator/auth/"];
const hasSession = () => localStorage.getItem(MOCK_SESSION_KEY) === "1";
const MIN_PASSPHRASE = 12;
const MIN_SETUP_CODE = 6;

export const handlers = [
  http.all(api("/*"), ({ request }) => {
    const path = new URL(request.url).pathname;
    if (hasSession() || PUBLIC_PATHS.some((p) => path.startsWith(p))) return;
    return err(401, "unauthenticated", "Sign in with your master passphrase.");
  }),
  http.get(api("/orchestrator/auth/status"), () => HttpResponse.json({ passphrase_set: !db.setupRequired, setup_required: db.setupRequired })),
  http.post(api("/orchestrator/auth/setup"), async ({ request }) => {
    const { passphrase, setup_code } = (await request.json()) as { passphrase: string; setup_code?: string };
    if ((setup_code ?? "").trim().length < MIN_SETUP_CODE) return err(401, "invalid_setup_code", "That setup code didn’t match the one in the orchestrator logs.");
    if (passphrase.length < MIN_PASSPHRASE) return err(422, "weak_passphrase", `Use at least ${MIN_PASSPHRASE} characters.`);
    db.setupRequired = false;
    localStorage.setItem(MOCK_SESSION_KEY, "1");
    return new HttpResponse(null, { status: 204 });
  }),
  http.post(api("/orchestrator/auth/login"), async ({ request }) => {
    const { passphrase } = (await request.json()) as { passphrase: string };
    await sleep(400);
    if (passphrase.length < MIN_PASSPHRASE) return err(401, "bad_passphrase", "That passphrase didn’t match. Check caps lock and try again.");
    localStorage.setItem(MOCK_SESSION_KEY, "1");
    return new HttpResponse(null, { status: 204 });
  }),
  http.post(api("/orchestrator/auth/logout"), () => {
    localStorage.setItem(MOCK_SESSION_KEY, "0");
    return new HttpResponse(null, { status: 204 });
  }),
  http.get(api("/marketdata/sodax/tokens"), ({ request }) => {
    const kind = new URL(request.url).searchParams.get("kind");
    return HttpResponse.json({ tokens: kind ? F.TOKENS.filter((t) => t.kind === kind) : F.TOKENS });
  }),
  http.get(api("/marketdata/stocks"), () => HttpResponse.json({ tokens: F.TOKENS.filter((t) => t.kind === "stock") })),
  http.get(api("/marketdata/price"), ({ request }) => {
    const asset = new URL(request.url).searchParams.get("asset") ?? "HBAR";
    if (!(asset in F.PRICES)) return err(404, "unknown_asset", `No price for ${asset}`);
    return HttpResponse.json({ asset, venue: "best", px: String(F.PRICES[asset]), ts: new Date().toISOString(), source: "chainlink", stale: asset === "TSLA", ...(F.STOCK_SYMBOLS.includes(asset) && { market_open: false }) });
  }),
  http.get(api("/marketdata/history"), ({ request }) => {
    const p = new URL(request.url).searchParams;
    const asset = p.get("asset") ?? "HBAR";
    return HttpResponse.json({ asset, tf: p.get("tf") ?? "1h", candles: F.makeCandles(asset) });
  }),
  http.get(api("/marketdata/funding"), ({ request }) => {
    const symbol = new URL(request.url).searchParams.get("symbol") ?? "HBAR";
    if (F.STOCK_SYMBOLS.includes(symbol)) return HttpResponse.json({ rows: [] });
    const px = String(F.PRICES[symbol] ?? 1);
    return HttpResponse.json({
      rows: [
        { venue: "binance", rate: "0.000041", oi: "48210000", mark: px, index: px, ts: new Date().toISOString() },
        { venue: "bybit", rate: "0.000018", oi: "21900000", mark: px, index: px, ts: new Date().toISOString() },
        { venue: "hyperliquid", rate: "-0.000007", oi: "9800000", mark: px, index: px, ts: new Date().toISOString() },
      ],
    });
  }),
  http.get(api("/marketdata/news"), ({ request }) => {
    const asset = new URL(request.url).searchParams.get("asset");
    return HttpResponse.json({ items: asset ? F.NEWS.filter((n) => n.tickers.includes(asset)) : F.NEWS });
  }),
  http.get(api("/marketdata/stream"), ({ request }) => {
    const channels = new URL(request.url).searchParams.get("channels") ?? "";
    const prices: Record<string, number> = { ...F.PRICES, ...Object.fromEntries(F.HTOKENS.filter((t) => t.source).map((t) => [t.symbol, Number(t.price)])) };
    const wanted = channels.split(",").map((c) => c.split(".").pop() ?? "");
    const assets = wanted.includes("*") ? Object.keys(prices) : [...new Set(wanted.filter((a) => a in prices))];
    const last = Object.fromEntries(assets.map((a) => [a, prices[a]]));
    return sseResponse(async (send, closed) => {
      while (!closed()) {
        await sleep(1500);
        for (const asset of assets) {
          last[asset] *= 1 + (Math.random() - 0.5) * 0.004;
          send("tick", { asset, venue: "best", px: last[asset].toPrecision(6), ts: new Date().toISOString(), src: "chainlink" });
        }
        if (speed === 0) return;
      }
    });
  }),
  http.get(api("/marketdata/events/stream"), () =>
    sseResponse(async (send, closed) => {
      await sleep(4000);
      // one scripted demo per page load, even with StrictMode double-connects and reconnects
      if (closed() || db.demoScriptPlayed) {
        while (!closed() && speed > 0) await sleep(1000);
        return;
      }
      db.demoScriptPlayed = true;
      send("monitor.fired", pushEvent({ source: "strategy", type: "monitor.fired", severity: "info", payload: { monitor_id: "mon_hbar_dip", asset: "HBAR", condition: "px < 0.2820" }, cause_id: null, depth: 0 }));
      await sleep(3500);
      const decision: DecisionSummary = { id: 43, asset: "HBAR", verdict: "Buy", source: "rule:mon_hbar_dip", created_at: new Date().toISOString(), mode: db.mode.current };
      if (!db.decisions.some((d) => d.id === 43)) db.decisions.unshift(decision);
      const order = fill({ type: "swap", venue: "saucerswap", asset_in: "USDC", asset_out: "HBAR", amount: "20000000", decimals: 6, decision_id: 43, source: "rule:mon_hbar_dip" });
      send("order.filled", db.events.find((e) => e.payload.order_id === order.id));
    }),
  ),

  http.get(api("/orchestrator/forecast/latest"), ({ request }) => {
    const asset = new URL(request.url).searchParams.get("asset") ?? "HBAR";
    if (db.forecast.backend === "off") return err(503, "forecast_unavailable", "Forecasting is turned off in Settings.");
    const last = F.PRICES[asset] ?? 1;
    const f = (k: number) => (last * k).toPrecision(5);
    const precomputed = db.forecast.watchlist.includes(asset);
    return HttpResponse.json({ p_up: asset === "NVDA" ? 0.68 : 0.74, last: String(last), end_p5: f(0.955), end_p50: f(1.018), end_p95: f(1.071), low_p10: f(0.962), regime: "up", model: "Kronos-small", latency_ms: precomputed ? 0 : 1830, as_of: new Date().toISOString(), stale: false });
  }),

  http.get(api("/strategy/strategies"), () => HttpResponse.json({ strategies: db.strategies })),
  http.get(api("/strategy/strategies/:id"), ({ params }) => {
    const s = db.strategies.find((x) => x.id === params.id);
    return s ? HttpResponse.json(s) : err(404, "not_found", "Strategy not found");
  }),
  http.delete(api("/strategy/strategies/:id"), ({ params }) => {
    const s = db.strategies.find((x) => x.id === params.id);
    if (!s) return err(404, "not_found", "Strategy not found");
    s.status = "stopped";
    return HttpResponse.json(s);
  }),
  http.post(api("/orchestrator/strategies/draft"), async ({ request }) => {
    const { prompt } = (await request.json()) as { prompt: string };
    await sleep(900);
    return HttpResponse.json({ kind: "spec", spec: strategyFromEnglish(prompt), valid: !prompt.includes("nonsense"), errors: prompt.includes("nonsense") ? [{ path: "/spec/entry", message: "entry needs a condition" }] : [] });
  }),
  http.post(api("/strategy/strategies/validate"), async ({ request }) => {
    const body = (await request.json()) as { kind: string; source?: string; spec?: unknown };
    if (body.kind === "python" && !body.source?.includes("def on_bar")) {
      return HttpResponse.json({ valid: false, errors: [{ path: "/source", message: "source must define a top-level on_bar(history)" }] });
    }
    if (!body.spec) return HttpResponse.json({ valid: false, errors: [{ path: "/spec", message: "missing properties: 'assets', 'venue', 'timeframe', 'sizing'" }] });
    return HttpResponse.json({ valid: true, errors: [] });
  }),
  http.post(api("/strategy/strategies"), async ({ request }) => {
    const body = (await request.json()) as Omit<Strategy, "id" | "status" | "mode">;
    const s: Strategy = { ...body, id: `str_${db.nextId++}`, status: "paper", mode: "paper", paper_stats: { days: 0, trades: 0, max_drawdown_pct: 0, pnl: "0" } };
    db.strategies.unshift(s);
    return HttpResponse.json(s);
  }),
  http.post(api("/strategy/backtest"), () => {
    const id = `bt_${db.nextId++}`;
    db.backtests.set(id, Date.now());
    return HttpResponse.json({ id }, { status: 202 });
  }),
  http.get(api("/strategy/backtest/:id"), ({ params }) => {
    const started = db.backtests.get(String(params.id));
    if (started === undefined) return err(404, "not_found", "Backtest not found");
    if (Date.now() - started < 1800 * speed) return HttpResponse.json({ id: String(params.id), status: "running" } satisfies Backtest);
    return HttpResponse.json({
      id: String(params.id),
      status: "done",
      report: {
        trades: 38,
        win_rate: 0.58,
        pnl_pct: 14.2,
        max_drawdown_pct: 6.8,
        sharpe: 1.41,
        equity: equityCurve(),
        warnings: ["Only 38 trades: results are noisy.", "Fees assume SaucerSwap 0.30% tier; deeper pools may differ."],
      },
    } satisfies Backtest);
  }),
  http.get(api("/strategy/events"), () => HttpResponse.json({ events: db.events })),

  http.get(api("/marketdata/htokens"), () => HttpResponse.json(F.HTOKENS)),
  http.get(api("/executor/fund"), () => (db.fund ? HttpResponse.json(db.fund) : err(404, "no_fund", "You have not created a fund yet."))),
  http.get(api("/executor/funds"), () =>
    HttpResponse.json(db.fund ? [{ vault: db.fund.vault, name: db.fund.name, symbol: db.fund.symbol, navUsd: db.fund.navUsd }] : []),
  ),
  http.post(api("/executor/fund"), async ({ request }) => {
    const body = (await request.json()) as CreateFundInput;
    if (!body.name?.trim() || !/^[A-Z0-9]{2,8}$/.test(body.symbol ?? "")) return err(422, "invalid_fund", "Give the fund a name and a 2–8 character symbol.");
    await sleep(3200);
    db.fund = F.makeFund(body.name.trim(), body.symbol);
    F.fundEvents(db.fund).toReversed().forEach((e) => db.events.unshift({ ...e, id: db.nextId++ }));
    return HttpResponse.json(db.fund, { status: 201 });
  }),
  http.post(api("/executor/fund/settle"), async () => {
    if (!db.fund) return err(404, "no_fund", "You have not created a fund yet.");
    await sleep(1400);
    return HttpResponse.json({ tx: settleFund(db.fund) });
  }),
  http.get(api("/executor/fund/investors"), () => HttpResponse.json({ vault: db.fund?.vault, investors: db.investors })),
  http.post(api("/executor/fund/investors"), async ({ request }) => {
    const { address } = (await request.json()) as { address: string };
    if (!/^0x[0-9a-fA-F]{40}$/.test(address)) return err(400, "invalid_investor", "investor must be a non-zero 0x address");
    if (!db.investors.some((a) => a.toLowerCase() === address.toLowerCase())) db.investors.push(address);
    return HttpResponse.json(investorTx(address, true));
  }),
  http.delete(api("/executor/fund/investors/:address"), ({ params }) => {
    const address = String(params.address);
    db.investors = db.investors.filter((a) => a.toLowerCase() !== address.toLowerCase());
    return HttpResponse.json(investorTx(address, false));
  }),
  http.post(api("/executor/fund/active"), async ({ request }) => {
    const { vault } = (await request.json()) as { vault: string };
    if (db.fund?.vault !== vault) return err(404, "unknown_fund", "No fund with that vault address.");
    return HttpResponse.json({ vault });
  }),
  http.get(api("/executor/portfolio"),() => HttpResponse.json({ ...F.PORTFOLIO, mode: db.mode.current })),
  http.get(api("/executor/orders"), ({ request }) => {
    const status = new URL(request.url).searchParams.get("status");
    return HttpResponse.json({ orders: (status ? db.orders.filter((o) => o.status === status) : db.orders).map(F.toWireOrder) });
  }),
  http.post(api("/executor/orders/:id/cancel"), ({ params }) => {
    const order = db.orders.find((o) => o.id === params.id);
    if (!order) return err(404, "not_found", "Order not found");
    order.status = "cancelled";
    return HttpResponse.json({ order });
  }),
  http.post(api("/executor/propose"), async ({ request }) => HttpResponse.json(propose((await request.json()) as Action))),
  http.get(api("/executor/approvals"), () => HttpResponse.json({ approvals: db.approvals })),
  http.post(api("/executor/approvals/:id"), async ({ params, request }) => {
    const { approve } = (await request.json()) as { approve: boolean };
    const approval = db.approvals.find((a) => a.id === params.id);
    if (!approval) return err(404, "not_found", "Approval expired or already handled");
    db.approvals = db.approvals.filter((a) => a.id !== params.id);
    if (!approve) return HttpResponse.json({ result: "rejected" });
    const order = fill(approval.action);
    return HttpResponse.json({ result: "executed", order_id: order.id });
  }),
  http.get(api("/executor/limits"), () => HttpResponse.json(db.limits)),
  http.post(api("/executor/limits"), async ({ request }) => {
    const { changes, by } = (await request.json()) as { changes: Record<string, string>; by: string };
    const unknown = Object.keys(changes).find((k) => !(k in F.LIMIT_DEFAULTS));
    if (unknown) return err(400, "invalid_limit", `policy: invalid limit: unknown key "${unknown}"`);
    const applied: Record<string, string> = {};
    for (const [key, value] of Object.entries(changes)) {
      if (isLoosening(key, db.limits.limits[key], value)) {
        db.limits.pending.push({ id: db.nextId++, key, old: db.limits.limits[key], new: value, by, status: "pending", created_at: new Date().toISOString() });
      } else {
        db.limits.limits[key] = applied[key] = value;
      }
    }
    return HttpResponse.json({ applied, pending: db.limits.pending });
  }),
  http.post(api("/executor/limits/pending/:id/confirm"), ({ params }) => {
    const change = db.limits.pending.find((p) => p.id === Number(params.id));
    if (!change) return err(404, "not_found", "Pending change not found");
    db.limits.limits[change.key] = change.new;
    db.limits.pending = db.limits.pending.filter((p) => p.id !== change.id);
    return HttpResponse.json({ ...change, status: "confirmed" });
  }),
  http.get(api("/executor/mode"), () => HttpResponse.json(db.mode)),
  http.post(api("/executor/mode"), async ({ request }) => {
    const body = (await request.json()) as { mode: Mode; confirmation?: string };
    if (body.mode === "live" && body.confirmation !== "GO LIVE") return err(400, "confirmation_required", 'Type "GO LIVE" to confirm.');
    db.mode.current = body.mode;
    pushEvent({ source: "executor", type: "mode.changed", severity: "warn", payload: { mode: body.mode }, cause_id: null, depth: 0 });
    return HttpResponse.json({ current: body.mode, warning: "Not recommended — run in paper ≥7 days first", paper_stats: F.STRATEGIES[0].paper_stats });
  }),
  http.post(api("/executor/pause"), () => {
    db.mode.paused = true;
    const cancelled = db.orders.filter((o) => o.status === "open" || o.status === "submitted");
    cancelled.forEach((o) => (o.status = "cancelled"));
    pushEvent({ source: "executor", type: "risk.breach", severity: "critical", payload: { check: "paused", cancelled: cancelled.length }, cause_id: null, depth: 0 });
    return HttpResponse.json({ paused: true, cancelled: cancelled.length });
  }),
  http.post(api("/executor/resume"), () => {
    db.mode.paused = false;
    return HttpResponse.json({ paused: false });
  }),
  http.get(api("/executor/wallet"), () => HttpResponse.json(db.wallet)),
  http.post(api("/executor/wallet/import"), async ({ request }) => {
    const { private_key } = (await request.json()) as { private_key: string };
    if (!/^(0x)?[0-9a-f]{64}$/i.test(private_key.trim())) return err(422, "invalid_key", "That is not a 32-byte ECDSA private key (64 hex characters).");
    return HttpResponse.json({ ...db.wallet, balances: undefined });
  }),
  http.post(api("/executor/wallet/generate"), () =>
    HttpResponse.json({
      account_id: "",
      evm_address: db.wallet.evm_address,
      locked: false,
      created_via: "generated",
      backup: { version: 1, evm_address: db.wallet.evm_address, key_ciphertext: "Zm9vYmFyLWVuY3J5cHRlZC1rZXk=", kdf_params: { kdf: "argon2id" } },
    }),
  ),
  http.post(api("/executor/wallet/unlock"), async ({ request }) => {
    const { passphrase } = (await request.json()) as { passphrase: string };
    if (passphrase.length < 12) return err(401, "bad_passphrase", "Wrong passphrase.");
    db.wallet.locked = false;
    return HttpResponse.json(db.wallet);
  }),
  http.get(api("/executor/decisions/hcs"), ({ request }) => {
    const id = Number(new URL(request.url).searchParams.get("decision_id"));
    return HttpResponse.json({ records: F.hcsRecords(id) });
  }),

  http.post(api("/orchestrator/chat"), async ({ request }) => {
    const { message, session_id } = (await request.json()) as { message: string; session_id?: string };
    const script = chatScript(message);
    return sseResponse(async (send) => {
      for (const e of script.events) {
        await sleep(e.event === "token" ? 28 : script.pause * 4);
        send(e.event, e.data);
      }
      send("done", { session_id: session_id ?? "ses_demo" });
    });
  }),
  http.post(api("/orchestrator/trigger"), async ({ request }) => {
    const { asset } = (await request.json()) as { asset: string };
    const decision_id = registerDecision(asset, "Buy");
    const progress = (stage: string, agent: string | undefined, summary: string) =>
      pushEvent({ source: "orchestrator", type: "committee.progress", severity: "info", payload: { decision_id, asset, stage, agent, status: "done", summary }, cause_id: null, depth: 0 });
    progress("start", undefined, "");
    progress("analysts", "market", "Trend intact above the 50-day average.");
    progress("pm", "pm", "Buy, sized small with a 3% stop.");
    progress("verdict", undefined, "Buy, 72% confident");
    return HttpResponse.json({ accepted: true, asset }, { status: 202 });
  }),
  http.get(api("/orchestrator/sessions"), () =>
    HttpResponse.json({ sessions: [{ id: "7", title: "How does NVDA look right now?", updated_at: new Date().toISOString(), messages: 4 }] }),
  ),
  http.get(api("/orchestrator/sessions/:id/messages"), () => HttpResponse.json({ messages: [] })),
  http.get(api("/orchestrator/decisions"),({ request }) => {
    const asset = new URL(request.url).searchParams.get("asset");
    return HttpResponse.json({ decisions: asset ? db.decisions.filter((d) => d.asset === asset) : db.decisions });
  }),
  http.post(api("/orchestrator/decisions/:id/execute"), ({ params }) => {
    const action = decisionAction(Number(params.id));
    const decision_id = Number(params.id);
    if (!action || db.executed.has(decision_id)) return err(409, "not_executable", `Decision ${params.id} has no trade to execute, or it was already sent.`);
    db.executed.add(decision_id);
    return HttpResponse.json({ decision_id, proposal: propose({ ...action, decision_id, source: "user" }) });
  }),
  http.get(api("/orchestrator/decisions/:id"), ({ params }) => {
    const summary = db.decisions.find((d) => d.id === Number(params.id));
    return summary ? HttpResponse.json(F.makeDecision(summary)) : err(404, "not_found", `Decision ${params.id} not found`);
  }),
  http.get(api("/orchestrator/llm/connections"), () => HttpResponse.json({ connections: db.llm })),
  http.post(api("/orchestrator/llm/connections"), async ({ request }) => {
    const body = (await request.json()) as Omit<LlmConnectionInput, "api_key"> & { api_key?: string };
    const hasKey = !!body.api_key;
    delete body.api_key;
    if (!body.name || !["openai", "anthropic"].includes(body.type)) return err(400, "invalid_connection", "name and type (openai|anthropic) are required");
    await sleep(300);
    const id = db.nextId++;
    db.llm.push({ extra_params: {}, tls_mode: "verify", max_concurrency: 1, unlimited: false, ...body, has_key: hasKey, id });
    return HttpResponse.json({ id }, { status: 201 });
  }),
  http.post(api("/orchestrator/llm/connections/:id/test"), async ({ params }) => {
    await sleep(600);
    if (!db.llm.some((c) => c.id === Number(params.id))) return err(404, "not_found", "connection not found");
    return HttpResponse.json({ tools: true, json: true, latency_ms: 640 });
  }),
  http.post(api("/orchestrator/llm/models"), async ({ request }) => {
    const body = (await request.json()) as LlmModelsQuery;
    await sleep(200);
    if ("connection_id" in body) {
      if (!db.llm.some((c) => c.id === body.connection_id)) return err(404, "not_found", "connection not found");
    } else if (body.api_key === "bad") return err(422, "invalid_api_key", "the provider rejected that API key");
    return HttpResponse.json({ models: F.LLM_MODELS });
  }),
  http.get(api("/orchestrator/llm/roles"), () => HttpResponse.json({ roles: db.roles })),
  http.post(api("/orchestrator/llm/roles"), async ({ request }) => {
    const binding = (await request.json()) as LlmRoleBinding;
    if (!binding.role || !binding.model || !binding.connection_id) return err(400, "invalid_role", "role, connection_id and model are required");
    db.roles = [...db.roles.filter((r) => r.role !== binding.role), binding];
    return HttpResponse.json(binding);
  }),
  http.get(api("/orchestrator/llm/usage"), () =>
    HttpResponse.json({ rows: [{ connection: "Groq", role: "deep", input_tokens: 182_400, output_tokens: 21_300, budget: 1_000_000 }, { connection: "Groq", role: "quick", input_tokens: 96_000, output_tokens: 8_400, budget: 1_000_000 }] }),
  ),
  http.get(api("/orchestrator/forecast/settings"), () => HttpResponse.json(db.forecast)),
  http.put(api("/orchestrator/forecast/settings"), async ({ request }) => {
    const { token, ...rest } = (await request.json()) as ForecastSettings & { token?: string };
    if (rest.backend === "remote" && !/^https?:\/\//.test(rest.url)) return err(422, "invalid_url", "Enter the full URL, like http://gpu-box:8090.");
    db.forecast = { ...rest, token_set: !!token || db.forecast.token_set };
    return HttpResponse.json(db.forecast);
  }),
  http.post(api("/orchestrator/forecast/settings/test"), async () => {
    const devices = { builtin_cpu: "cpu", builtin_gpu: "cuda:0 (RTX 4090)", native: "mps (Apple M3 Pro)", remote: "cuda:0 (A10G)", off: "none" } as const;
    const perPath = { builtin_cpu: 42, builtin_gpu: 3, native: 9, remote: 5, off: 0 }[db.forecast.backend];
    await sleep(Math.min(2500, 400 + perPath * db.forecast.paths * (db.forecast.max_context / 256) * 0.3));
    if (db.forecast.backend === "off") return err(409, "forecast_off", "Forecasting is off. Pick a backend first.");
    return HttpResponse.json({ reachable: true, device: devices[db.forecast.backend], latency_ms: Math.round(perPath * db.forecast.paths * (db.forecast.max_context / 256) + 120), p_up: 0.71 });
  }),
  http.get(api("/executor/settings/network"), () => HttpResponse.json(db.network)),
  http.put(api("/executor/settings/network"), async ({ request }) => {
    const body = (await request.json()) as NetworkSettingsUpdate;
    await sleep(600);
    if (body.hedera_rpc_url !== undefined) {
      const url = body.hedera_rpc_url.trim();
      if (url && !/^https?:\/\/[^\s/]+/.test(url)) return err(422, "rpc_invalid", "That RPC URL didn’t answer eth_chainId.");
      if (/testnet|previewnet/.test(url)) return err(422, "rpc_wrong_chain", "That RPC is not Hedera mainnet (chain id 0x127).");
      db.network.hedera_rpc = url ? { url_masked: maskUrl(url), source: "user" } : { url_masked: "https://mainnet.hashio.io/api", source: "default" };
    }
    if (body.sodax_api_key !== undefined) {
      if (body.sodax_api_key.length < 16) return err(422, "sodax_key_invalid", "SODAX rejected that key.");
      db.network.sodax_key_set = true;
    }
    return HttpResponse.json(db.network);
  }),
  http.get(api("/orchestrator/agent-tokens"), () => HttpResponse.json({ tokens: db.tokens })),
  http.post(api("/orchestrator/agent-tokens"), async ({ request }) => {
    const body = (await request.json()) as { name: string; client: "claude-code" | "codex" | "opencode"; scopes: string[] };
    const created = { ...body, id: `tok_${db.nextId++}`, created_at: new Date().toISOString(), token: `hdr_${crypto.randomUUID().replaceAll("-", "")}` };
    db.tokens.push({ ...created, token: undefined });
    return HttpResponse.json(created);
  }),
  http.delete(api("/orchestrator/agent-tokens/:id"), ({ params }) => {
    db.tokens = db.tokens.filter((t) => t.id !== params.id);
    return HttpResponse.json({ ok: true });
  }),
  http.get(api("/strategy/integrations/telegram"), () => HttpResponse.json(db.telegram)),
  http.put(api("/strategy/integrations/telegram"), async ({ request }) => {
    const { bot_token, chat_id } = (await request.json()) as { bot_token: string; chat_id: string };
    await sleep(500);
    if (!/^\d+:[\w-]{20,}$/.test(bot_token)) return err(422, "invalid_token", "That does not look like a bot token from @BotFather.");
    if (!/^-?\d+$/.test(chat_id)) return err(422, "invalid_chat_id", "A chat id is a number, like 51288731.");
    db.telegram = { configured: true, chat_id };
    return HttpResponse.json(db.telegram);
  }),
];
