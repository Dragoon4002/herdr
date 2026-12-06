export const PREF = {
  watchlist: "herdr.watchlist",
  stocksNoticeAck: "herdr.stocks_notice_ack_at",
  setupStep: "herdr.setup.step",
  ownAgent: "herdr.own_agent",
} as const;

export const DEFAULT_WATCHLIST = ["HBAR", "SAUCE", "NVDA", "USDC"];

export interface RiskPreset {
  id: "conservative" | "balanced" | "aggressive";
  name: string;
  blurb: string;
  limits: Record<string, string>;
}

export const LIMIT_LABELS: Record<string, { label: string; unit: "bps" | "$" | "p" | "s" | ""; help: string }> = {
  risk_per_trade_bps: { label: "Risk per trade", unit: "bps", help: "Most of your equity one trade may lose if its stop is hit." },
  max_position_bps: { label: "Max position", unit: "bps", help: "Largest share of the portfolio one asset may reach." },
  per_trade_usd: { label: "Per-trade cap", unit: "$", help: "Largest single trade the agent may place." },
  per_day_usd: { label: "Daily spend cap", unit: "$", help: "Total the agent may spend per UTC day, trades plus gas." },
  approval_above_usd: { label: "Ask me above", unit: "$", help: "Trades larger than this wait for your approval." },
  drawdown_kill_bps: { label: "Drawdown kill", unit: "bps", help: "Pause everything if equity falls this far from its peak." },
  forecast_p_up_min: { label: "Forecast filter", unit: "p", help: "Minimum Kronos probability of a higher close before buying." },
  slippage_bps: { label: "Max slippage", unit: "bps", help: "Worst price impact a swap may take against its quote." },
  oracle_deviation_bps: { label: "Oracle deviation", unit: "bps", help: "Largest gap allowed between venue price and the oracle (live only)." },
  cooldown_sec: { label: "Cooldown after a denial", unit: "s", help: "How long an asset rests after the gate denies a trade on it." },
  approval_ttl_sec: { label: "Approval expiry", unit: "s", help: "How long a trade waits for your approval before it expires." },
  chase_max_moves: { label: "Limit chase moves", unit: "", help: "How many times a limit order may be moved toward the market." },
  chase_max_distance_bps: { label: "Limit chase distance", unit: "bps", help: "How far a chased limit order may drift from its first price." },
};

// Mirrors the executor: a higher value is tighter only for the forecast filter and the cooldown.
const HIGHER_IS_TIGHTER = new Set(["forecast_p_up_min", "cooldown_sec"]);
export const isLoosening = (key: string, from: string, to: string) =>
  HIGHER_IS_TIGHTER.has(key) ? Number(to) < Number(from) : Number(to) > Number(from);

export const RISK_PRESETS: RiskPreset[] = [
  {
    id: "conservative",
    name: "Conservative",
    blurb: "Small, slow, asks often. Good for the first weeks.",
    limits: { risk_per_trade_bps: "50", max_position_bps: "1000", per_trade_usd: "10", per_day_usd: "25", approval_above_usd: "10", drawdown_kill_bps: "500", forecast_p_up_min: "0.75" },
  },
  {
    id: "balanced",
    name: "Balanced",
    blurb: "The defaults. Lets the agent act on small trades alone.",
    limits: { risk_per_trade_bps: "100", max_position_bps: "2000", per_trade_usd: "20", per_day_usd: "50", approval_above_usd: "20", drawdown_kill_bps: "1000", forecast_p_up_min: "0.70" },
  },
  {
    id: "aggressive",
    name: "Aggressive",
    blurb: "Bigger size and fewer approvals. Expect deeper drawdowns.",
    limits: { risk_per_trade_bps: "200", max_position_bps: "3500", per_trade_usd: "100", per_day_usd: "250", approval_above_usd: "100", drawdown_kill_bps: "2000", forecast_p_up_min: "0.60" },
  },
];
