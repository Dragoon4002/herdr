import type {
  AgentToken,
  Approval,
  Candle,
  DecisionSummary,
  DecisionWire,
  Fund,
  HcsRecord,
  HToken,
  HerdrEvent,
  Limits,
  LlmConnection,
  LlmRoleBinding,
  NewsItem,
  Order,
  OrderWire,
  Portfolio,
  SodaxToken,
  Strategy,
  Verdict,
} from "@/lib/api/types";

const HOUR = 3_600_000;
export const NOW = Date.now();
const ago = (hours: number) => new Date(NOW - hours * HOUR).toISOString();

const token = (
  symbol: string,
  name: string,
  kind: SodaxToken["kind"],
  token_id: string,
  decimals: number,
): SodaxToken => ({
  symbol,
  name,
  kind,
  token_id,
  evm_address: `0x${token_id.split(".")[2].padStart(40, "0")}`,
  decimals,
  tradable_quotes: symbol === "USDC" ? ["HBAR"] : symbol === "HBAR" ? ["USDC"] : ["USDC", "HBAR"],
});

export const TOKENS: SodaxToken[] = [
  token("HBAR", "Hedera", "native", "0.0.0", 8),
  token("SAUCE", "SaucerSwap", "crypto", "0.0.731861", 6),
  token("WBTC", "Wrapped Bitcoin", "crypto", "0.0.1055483", 8),
  token("WETH", "Wrapped Ether", "crypto", "0.0.541564", 8),
  token("HBARX", "Stader HBARX", "crypto", "0.0.834116", 8),
  token("PACK", "HashPack", "crypto", "0.0.4794920", 6),
  token("USDC", "USD Coin", "stable", "0.0.456858", 6),
  token("USDT", "Tether USD", "stable", "0.0.1055472", 6),
  token("NVDA", "NVIDIA", "stock", "0.0.9100101", 8),
  token("AAPL", "Apple", "stock", "0.0.9100102", 8),
  token("TSLA", "Tesla", "stock", "0.0.9100103", 8),
  token("SPY", "S&P 500 ETF", "stock", "0.0.9100104", 8),
  token("QQQ", "Nasdaq 100 ETF", "stock", "0.0.9100105", 8),
  token("MSFT", "Microsoft", "stock", "0.0.9100106", 8),
  token("AMZN", "Amazon", "stock", "0.0.9100107", 8),
  token("META", "Meta Platforms", "stock", "0.0.9100108", 8),
  token("COIN", "Coinbase", "stock", "0.0.9100109", 8),
];

export const PRICES: Record<string, number> = {
  HBAR: 0.2814,
  SAUCE: 0.0612,
  WBTC: 98_412.5,
  WETH: 3_712.4,
  HBARX: 0.3712,
  PACK: 0.0418,
  USDC: 1,
  USDT: 1.0002,
  NVDA: 184.62,
  AAPL: 241.18,
  TSLA: 402.77,
  SPY: 611.3,
  QQQ: 528.9,
  MSFT: 468.21,
  AMZN: 226.4,
  META: 682.15,
  COIN: 312.6,
  BTC: 98_455.1,
  ETH: 3_714.8,
};

export const STOCK_SYMBOLS = TOKENS.filter((t) => t.kind === "stock").map((t) => t.symbol);

function seeded(seed: number) {
  let s = seed;
  return () => {
    s = (s * 16807) % 2147483647;
    return s / 2147483647;
  };
}

export function makeCandles(asset: string, count = 240): Candle[] {
  const rand = seeded([...asset].reduce((a, c) => a + c.charCodeAt(0) * 31, 7));
  const end = PRICES[asset] ?? 1;
  const vol = 0.012;
  const closes: number[] = [end];
  for (let i = 1; i < count; i++) closes.unshift(closes[0] * (1 - (rand() - 0.5) * 2 * vol - 0.0006));
  return closes.map((c, i) => {
    const o = i === 0 ? c * (1 + (rand() - 0.5) * vol) : closes[i - 1];
    const h = Math.max(o, c) * (1 + rand() * vol * 0.6);
    const l = Math.min(o, c) * (1 - rand() * vol * 0.6);
    const fix = (n: number) => n.toPrecision(6);
    return { ts: ago(count - 1 - i), o: fix(o), h: fix(h), l: fix(l), c: fix(c), v: String(Math.round(rand() * 900_000 + 50_000)) };
  });
}

export const PORTFOLIO: Portfolio = {
  mode: "paper",
  equity: "9771.16",
  cash: [
    { asset: "USDC", amount: "6412330000", decimals: 6 },
    { asset: "HBAR", amount: "42000000000", decimals: 8 },
  ],
  positions: [
    { asset: "HBAR", qty: "520000000000", decimals: 8, avg_cost: "0.2650", px: "0.2814", pnl: "85.28" },
    { asset: "NVDA", qty: "500000000", decimals: 8, avg_cost: "179.10", px: "184.62", pnl: "27.60" },
    { asset: "SAUCE", qty: "4100000000", decimals: 6, avg_cost: "0.0655", px: "0.0612", pnl: "-17.63" },
    { asset: "SPY", qty: "100000000", decimals: 8, avg_cost: "604.20", px: "611.30", pnl: "7.10" },
  ],
};

const swap = (asset_in: string, asset_out: string, amount: string, decimals: number, venue: Order["action"]["venue"] = "saucerswap") => ({
  type: (venue === "sodax" ? "stock_swap" : "swap") as Order["action"]["type"],
  venue,
  asset_in,
  asset_out,
  amount,
  decimals,
  source: "committee",
});

export const ORDERS: Order[] = [
  {
    id: "101",
    mode: "paper",
    status: "open",
    action: { ...swap("USDC", "HBAR", "40000000", 6, "saucerswap_orderbook"), type: "limit_place", price: "0.2702" },
    created_at: ago(3),
  },
  { id: "102", mode: "paper", status: "submitted", action: swap("USDC", "AAPL", "25000000", 6, "sodax"), created_at: ago(0.2) },
  { id: "103", mode: "paper", status: "filled", action: swap("USDC", "NVDA", "20000000", 6, "sodax"), created_at: ago(5), filled_px: "183.95", tx_id: "0.0.4821337@1765020001.112" },
  { id: "104", mode: "paper", status: "filled", action: swap("USDC", "HBAR", "20000000", 6), created_at: ago(9), filled_px: "0.2741", tx_id: "0.0.4821337@1765005601.880" },
  { id: "105", mode: "paper", status: "failed", action: swap("HBAR", "SAUCE", "50000000000", 8), created_at: ago(26) },
];

// Executor GET /orders rows are flat ledger records (internal/executor/ledger.Order).
export const toWireOrder = (o: Order): OrderWire => ({
  id: Number(o.id) || 0,
  venue: o.action.venue,
  type: o.action.type,
  side: o.action.asset_in === "USDC" ? "buy" : "sell",
  asset_in: o.action.asset_in,
  asset_out: o.action.asset_out,
  amount: o.action.amount,
  decimals: o.action.decimals,
  price: o.action.price ?? null,
  status: o.status,
  venue_ref: o.tx_id ?? null,
  mode: o.mode,
  decision_id: o.action.decision_id ?? null,
  source: o.action.source,
  created_at: o.created_at,
});

export const APPROVALS: Approval[] = [
  {
    id: "apr_19",
    decision_id: 41,
    expires_at: new Date(NOW + 14 * 60_000).toISOString(),
    reason: "NVDA cleared the committee with Overweight; size $250 is above your $20 approval threshold.",
    action: { ...swap("USDC", "NVDA", "250000000", 6, "sodax"), decision_id: 41, stop: "171.80", target: "205.00" },
    risk: {
      passed: true,
      checks: [
        { name: "risk_per_trade", passed: true, detail: "0.7% of equity (max 1%)" },
        { name: "max_position", passed: true, detail: "NVDA would be 11% (max 20%)" },
        { name: "daily_cap", passed: true, detail: "$40 of $50 used" },
        { name: "approval_threshold", passed: false, detail: "$250 > $20 needs you" },
      ],
    },
  },
];

const LEGENDS = ["Buffett", "Munger", "Graham", "Lynch", "Druckenmiller"] as const;

export const NVDA_VERDICT: Verdict = {
  asset: "NVDA",
  verdict: "Overweight",
  confidence: 72,
  p_up: 0.68,
  stop: "171.80",
  target: "205.00",
  decision_id: 42,
  bull_summary:
    "Data-center revenue still compounding above 60% a year and Blackwell supply is loosening. Price reclaimed the 50-day average on rising volume.",
  bear_summary:
    "Valuation already prices in two more beats. Tokenized NVDA trades through the weekend while the oracle is frozen, so gap risk on Monday open is real.",
  legends: [
    { legend: "Buffett", signal: "neutral", confidence: 55, reasoning: "Wonderful business, but I would rather wait for a fairer price than chase this one." },
    { legend: "Munger", signal: "bullish", confidence: 61, reasoning: "Dominant moat in accelerated computing; the incentives of its customers all point to more spend." },
    { legend: "Graham", signal: "bearish", confidence: 70, reasoning: "Price is far above any conservative estimate of intrinsic value. No margin of safety." },
    { legend: "Lynch", signal: "bullish", confidence: 74, reasoning: "Earnings growth still outruns the multiple. PEG near 1.1 for a category leader is fine." },
    { legend: "Druckenmiller", signal: "bullish", confidence: 80, reasoning: "Liquidity is easing and leadership is narrow. Ride the strongest horse with a tight stop." },
  ],
};

export const HBAR_VERDICT: Verdict = {
  asset: "HBAR",
  verdict: "Buy",
  confidence: 77,
  p_up: 0.74,
  stop: "0.2650",
  target: "0.3120",
  decision_id: 43,
  bull_summary: "Kronos sees 74% odds of a higher close in 24h. Funding is flat, so the move is spot-led, not leverage.",
  bear_summary: "HBAR is still below the weekly high and SaucerSwap depth thins above 0.29.",
  legends: [{ legend: "Druckenmiller", signal: "bullish", confidence: 71, reasoning: "Momentum plus neutral funding is the setup I want. Size small, trail the stop." }],
};

const VERDICTS = ["Buy", "Hold", "Overweight", "Overweight", "Hold", "Underweight", "Buy", "Hold"] as const;
const ASSETS = ["HBAR", "NVDA", "SAUCE", "TSLA", "HBAR", "SPY", "AAPL", "HBARX"];
const SOURCES = ["rule:mon_hbar_dip", "committee", "rule:mon_sauce_rsi", "agent:claude-code", "committee", "user", "committee", "rule:mon_hbarx"];

export const DECISIONS: DecisionSummary[] = [
  { id: 42, asset: "NVDA", verdict: "Overweight", source: "committee", created_at: ago(0.4), mode: "paper" },
  { id: 41, asset: "NVDA", verdict: "Overweight", source: "committee", created_at: ago(1.1), mode: "paper" },
  ...ASSETS.map((asset, i) => ({
    id: 40 - i,
    asset,
    verdict: VERDICTS[i],
    source: SOURCES[i],
    created_at: ago(3 + i * 4.5),
    mode: "paper" as const,
  })),
];

export const hcsRecords = (id: number): HcsRecord[] => [
  {
    seq: 1200 + id,
    topic_id: "0.0.4821990",
    tx_id: `0.0.4821337@17650${id}0001.000`,
    hashscan_url: `https://hashscan.io/testnet/topic/0.0.4821990/message/${1200 + id}`,
  },
];

const PASSED_CHECKS = ["paused", "mode_mismatch", "stale_price", "risk_per_trade", "max_position", "daily_cap", "slippage"].map((name) => ({ name, passed: true }));

const DENIED_RISK = {
  passed: false,
  failed_check: "max_position",
  reason: "TSLA would be 24% of the portfolio; your max position is 20%.",
  checks: [...PASSED_CHECKS.slice(0, 4), { name: "max_position", passed: false, reason: "24% > 20%" }],
};

// Mirrors orchestrator GET /decisions/:id: the stored run, not the page model.
export function makeDecision(summary: DecisionSummary): DecisionWire {
  const verdict = summary.asset === "NVDA" ? NVDA_VERDICT : { ...HBAR_VERDICT, asset: summary.asset, verdict: summary.verdict };
  const denied = summary.asset === "TSLA";
  const action = summary.verdict === "Hold" ? null : { ...swap("USDC", summary.asset, "20000000", 6, STOCK_SYMBOLS.includes(summary.asset) ? "sodax" : "saucerswap"), decision_id: summary.id, p_up: String(verdict.p_up) };
  return {
    id: summary.id,
    trigger: summary.source.startsWith("rule:") ? { type: "monitor.fired", event_id: 900 + summary.id, payload: { asset: summary.asset } } : { source: summary.source },
    source: summary.source,
    asset: summary.asset,
    verdict: summary.verdict,
    reports: {
      analysts: {
        technical: `${summary.asset} is basing above the 50-period average; RSI 54 and rising.`,
        news: "Headline flow neutral-to-positive. No single story dominates.",
        onchain: "Net inflow to SaucerSwap pools over 24h; whales accumulating in small clips.",
        derivatives: "Perp funding +0.004% per 8h, open interest flat. No crowding.",
      },
      trader: `Propose ${summary.verdict === "Sell" ? "selling" : "buying"} $20 of ${summary.asset} with stop ${verdict.stop} and target ${verdict.target}.`,
      risk_team: { aggressive: "Approve. Odds favor us and the stop is defined.", neutral: "Approve at proposed size.", conservative: "Approve only at half size until the weekly high clears." },
      pm: { verdict: summary.verdict, confidence: verdict.confidence, stop: verdict.stop, target: verdict.target, size_usd: "20", rationale: `${summary.verdict}. Execute at proposed size.`, bull_summary: verdict.bull_summary, bear_summary: verdict.bear_summary },
      forecast: { p_up: verdict.p_up ?? undefined },
    },
    debate: [
      { side: "bull", round: 1, text: verdict.bull_summary },
      { side: "bear", round: 1, text: verdict.bear_summary },
      { side: "bull", round: 2, text: "The stop sits under last week's low, so the bear case costs us 6% at most against a 11% target." },
      { side: "bear", round: 2, text: "Fine on risk/reward, but size it small. Thin books above the high will make fills worse than the quote." },
    ],
    legends: verdict.legends,
    action,
    risk_result: action && { result: denied ? "denied" : "executed", order_id: 7000 + summary.id, mode: "paper", risk: denied ? DENIED_RISK : { passed: true, checks: PASSED_CHECKS } },
    hcs: null,
    created_at: summary.created_at,
  };
}

export const EVENTS: HerdrEvent[] = [
  { id: 1031, ts: ago(0.1), source: "executor", type: "approval.pending", severity: "warn", payload: { approval_id: "apr_19", asset: "NVDA", usd: "250" }, cause_id: null, depth: 0 },
  { id: 1030, ts: ago(0.4), source: "strategy", type: "strategy.signal", severity: "info", payload: { strategy_id: "str_hbar_mr", asset: "HBAR", side: "buy" }, cause_id: null, depth: 0 },
  { id: 1029, ts: ago(5), source: "executor", type: "order.filled", severity: "info", payload: { order_id: 103, asset: "NVDA", px: "183.95", decision_id: 40 }, cause_id: 1027, depth: 1 },
  { id: 1028, ts: ago(9), source: "marketdata", type: "data.stale", severity: "warn", payload: { venue: "sodax", asset: "TSLA", age_s: 95 }, cause_id: null, depth: 0 },
  { id: 1027, ts: ago(12), source: "executor", type: "risk.breach", severity: "critical", payload: { check: "max_position", asset: "TSLA", decision_id: 37 }, cause_id: null, depth: 0 },
  { id: 1026, ts: ago(16), source: "strategy", type: "monitor.fired", severity: "info", payload: { monitor_id: "mon_hbar_dip", asset: "HBAR", condition: "px < 0.27" }, cause_id: null, depth: 0 },
];

export const STRATEGIES: Strategy[] = [
  {
    id: "str_hbar_mr",
    name: "HBAR/USDC mean reversion",
    kind: "spec",
    status: "paper",
    mode: "paper",
    last_signal_at: ago(2),
    paper_stats: { days: 9, trades: 14, max_drawdown_pct: 3.1, pnl: "41.20" },
    spec: {
      assets: ["HBAR"],
      venue: "saucerswap",
      timeframe: "1h",
      indicators: { rsi: { type: "rsi", params: { period: 14 } }, bb: { type: "bbands", params: { period: 20, std: 2 } } },
      entry: { all: [{ lt: ["rsi", 30] }, { lt: ["close", "bb.lower"] }] },
      exit: { any: [{ gt: ["rsi", 60] }], stop: "3%", target: "6%" },
      sizing: { type: "risk_pct", value: 1 },
      filters: { forecast_p_up_gte: 0.6 },
      require_committee: false,
    },
  },
  {
    id: "str_stock_rot",
    name: "Mega-cap stock rotation",
    kind: "python",
    status: "paper",
    mode: "paper",
    last_signal_at: ago(20),
    paper_stats: { days: 3, trades: 2, max_drawdown_pct: 1.4, pnl: "-3.80" },
    source: "def on_bar(ctx):\n    ranked = ctx.rank(['NVDA','AAPL','MSFT'], by='momentum_20d')\n    ctx.hold(ranked[0], weight=0.1)\n",
  },
  {
    id: "str_sauce_brk",
    name: "SAUCE breakout",
    kind: "spec",
    status: "backtest",
    mode: "paper",
    paper_stats: { days: 0, trades: 0, max_drawdown_pct: 0, pnl: "0" },
  },
];

// Executor policy defaults (internal/executor/policy/limits.go).
export const LIMIT_DEFAULTS: Record<string, string> = {
  risk_per_trade_bps: "100",
  max_position_bps: "2000",
  per_trade_usd: "20",
  per_day_usd: "50",
  drawdown_kill_bps: "1000",
  approval_above_usd: "20",
  slippage_bps: "100",
  oracle_deviation_bps: "200",
  forecast_p_up_min: "0.70",
  cooldown_sec: "1800",
  approval_ttl_sec: "900",
  chase_max_moves: "3",
  chase_max_distance_bps: "300",
};

export const LIMITS: Limits = { limits: { ...LIMIT_DEFAULTS }, pending: [] };

export const LLM_CONNECTIONS: LlmConnection[] = [
  { id: 1, name: "Groq", type: "openai", base_url: "https://api.groq.com/openai/v1", extra_params: { reasoning_format: "hidden" }, tls_mode: "verify", max_concurrency: 3, unlimited: false, has_key: true },
  { id: 2, name: "Ollama", type: "openai", base_url: "http://ollama:11434/v1", extra_params: {}, tls_mode: "verify", max_concurrency: 1, unlimited: true, has_key: false },
];

export const LLM_MODELS = ["llama-3.3-70b-versatile", "openai/gpt-oss-120b", "qwen/qwen3-32b", "qwen/qwen3.8-27b"].map((id) => ({ id }));

export const LLM_ROLES: LlmRoleBinding[] = [{ role: "default", connection_id: 1, model: "qwen/qwen3.8-27b" }];

export const AGENT_TOKENS: AgentToken[] = [
  { id: "tok_1", name: "Laptop Claude Code", client: "claude-code", scopes: ["read", "analyze", "intent"], created_at: ago(50), last_used_at: ago(0.5) },
];

export const NEWS: NewsItem[] = [
  { id: "n1", source: "Reuters", ts: ago(1), title: "Nvidia supplier signals faster Blackwell ramp into Q1", url: "https://example.com/n1", tickers: ["NVDA"] },
  { id: "n2", source: "The Block", ts: ago(3), title: "Hedera council approves stablecoin-native fee schedule", url: "https://example.com/n2", tickers: ["HBAR"] },
  { id: "n3", source: "CoinDesk", ts: ago(6), title: "SaucerSwap V3 order book crosses $40M weekly volume", url: "https://example.com/n3", tickers: ["SAUCE", "HBAR"] },
  { id: "n4", source: "Bloomberg", ts: ago(8), title: "Tokenized equities volume on Hedera doubles month over month", url: "https://example.com/n4", tickers: ["NVDA", "AAPL", "TSLA", "SPY"] },
];

export const LEGEND_NAMES = LEGENDS;

const addr = (n: number) => `0x${n.toString(16).padStart(40, "0")}`;
const htoken = (symbol: string, kind: HToken["kind"], source: string, price: number, n: number): HToken => ({
  symbol,
  address: addr(0x4a00 + n),
  decimals: symbol === "hUSDC" ? 6 : 18,
  kind,
  source,
  price: String(price),
  stale: false,
});

export const HTOKENS: HToken[] = [
  htoken("hUSDC", "stable", "", 1, 0),
  htoken("hHBAR", "crypto", "HBAR", 0.2814, 1),
  htoken("hBTC", "crypto", "BTC", 98_455.1, 2),
  htoken("hETH", "crypto", "ETH", 3_714.8, 3),
  htoken("hSOL", "crypto", "SOL", 231.4, 4),
  htoken("hNVDA", "stock", "xyz:NVDA", 184.62, 5),
  htoken("hAAPL", "stock", "xyz:AAPL", 241.18, 6),
  htoken("hTSLA", "stock", "xyz:TSLA", 402.77, 7),
  htoken("hMSFT", "stock", "xyz:MSFT", 468.21, 8),
  htoken("hGOOGL", "stock", "xyz:GOOGL", 192.36, 9),
  htoken("hAMZN", "stock", "xyz:AMZN", 226.4, 10),
  htoken("hSP500", "index", "xyz:SP500", 6_082.5, 11),
  htoken("hNDX", "index", "xyz:XYZ100", 21_604.9, 12),
];

const SEED_HOLDINGS: [string, number][] = [
  ["hUSDC", 9_820],
  ["hNVDA", 22.4],
  ["hBTC", 0.041],
  ["hSP500", 0.52],
  ["hETH", 0.6],
];

export function makeFund(name: string, symbol: string): Fund {
  const holdings = SEED_HOLDINGS.map(([sym, qty]) => {
    const t = HTOKENS.find((h) => h.symbol === sym)!;
    return { symbol: sym, address: t.address, balance: String(qty), valueUsd: (qty * Number(t.price)).toFixed(2), weight: 0 };
  });
  const nav = holdings.reduce((s, h) => s + Number(h.valueUsd), 0);
  return {
    vault: "0x7a3be1c29e04d0f5b2a6c8e1d9f04b3a2c5e8d17",
    name,
    symbol,
    manager: "0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133",
    executor: "0x5262c1cC5a74ed6BDEFC2C6908C19B1A11af9133",
    uaid: "uaid:aid:7kVnq2pX9sGfH3mWbR8tYcLz4dE6uJ1aN5oQ;uid=0x7a3be1c29e04d0f5b2a6c8e1d9f04b3a2c5e8d17;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:0.0.5148822",
    decisionsTopic: "0.0.5148901",
    navUsd: nav.toFixed(2),
    sharePriceUsd: "1.0412",
    paused: false,
    holdings: holdings.map((h) => ({ ...h, weight: Number(h.valueUsd) / nav })),
    pending: { depositUsdc: "2500", redeemShares: "120", investors: 3 },
    lastSettle: { ts: ago(6), tx: "0x9f1c2b7e4d3a0c8b6e5f4a3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b" },
    hashscan: "https://hashscan.io/testnet",
  };
}

export const fundEvents = ({ vault, name, symbol }: Fund): Omit<HerdrEvent, "id">[] => [
  { ts: ago(0.3), source: "executor", type: "fund.trade", severity: "info", payload: { fund: vault, decision_id: 42, in: "hUSDC", out: "hNVDA", amountIn: "1000", amountOut: "5.41", tx: "0x3b9d1e7a5c2f4e6d8a0b1c3e5f7a9d2b4c6e8f0a1b3d5e7f9a2c4b6d8e0f1a3c" }, cause_id: null, depth: 1 },
  { ts: ago(2.5), source: "executor", type: "fund.trade", severity: "info", payload: { fund: vault, decision_id: 40, in: "hUSDC", out: "hBTC", amountIn: "4000", amountOut: "0.0406", tx: "0x5c1e9a3b7d2f4c6e8a0b2d4f6a8c0e2b4d6f8a0c2e4b6d8f0a2c4e6b8d0f2a4c" }, cause_id: null, depth: 1 },
  { ts: ago(6), source: "executor", type: "fund.settled", severity: "info", payload: { fund: vault, nav: "24871.30", share: "1.0412", deposits: 4, redemptions: 1, tx: "0x9f1c2b7e4d3a0c8b6e5f4a3d2c1b0a9f8e7d6c5b4a3f2e1d0c9b8a7f6e5d4c3b" }, cause_id: null, depth: 0 },
  { ts: ago(30), source: "executor", type: "fund.created", severity: "info", payload: { fund: vault, name, symbol }, cause_id: null, depth: 0 },
];
