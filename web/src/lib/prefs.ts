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

export const LIMIT_LABELS: Record<string, { label: string; unit: string; help: string }> = {
  risk_per_trade_pct: { label: "Risk per trade", unit: "%", help: "Most of your equity one trade may lose if its stop is hit." },
  max_position_pct: { label: "Max position", unit: "%", help: "Largest share of the portfolio one asset may reach." },
  per_trade_usd: { label: "Per-trade cap", unit: "$", help: "Largest single trade the agent may place." },
  daily_cap_usd: { label: "Daily spend cap", unit: "$", help: "Total the agent may spend per UTC day, trades plus gas." },
  approval_above_usd: { label: "Ask me above", unit: "$", help: "Trades larger than this wait for your approval." },
  drawdown_kill_pct: { label: "Drawdown kill", unit: "%", help: "Pause everything if equity falls this far from its peak." },
  forecast_p_up_gte: { label: "Forecast filter", unit: "p", help: "Minimum Kronos probability of a higher close before buying." },
};

// Lower is looser only for the forecast filter; every other limit loosens as it grows.
export const isLoosening = (key: string, from: string, to: string) =>
  key === "forecast_p_up_gte" ? Number(to) < Number(from) : Number(to) > Number(from);

export const RISK_PRESETS: RiskPreset[] = [
  {
    id: "conservative",
    name: "Conservative",
    blurb: "Small, slow, asks often. Good for the first weeks.",
    limits: { risk_per_trade_pct: "0.5", max_position_pct: "10", per_trade_usd: "10", daily_cap_usd: "25", approval_above_usd: "10", drawdown_kill_pct: "5", forecast_p_up_gte: "0.75" },
  },
  {
    id: "balanced",
    name: "Balanced",
    blurb: "The defaults. Lets the agent act on small trades alone.",
    limits: { risk_per_trade_pct: "1", max_position_pct: "20", per_trade_usd: "20", daily_cap_usd: "50", approval_above_usd: "20", drawdown_kill_pct: "10", forecast_p_up_gte: "0.70" },
  },
  {
    id: "aggressive",
    name: "Aggressive",
    blurb: "Bigger size and fewer approvals. Expect deeper drawdowns.",
    limits: { risk_per_trade_pct: "2", max_position_pct: "35", per_trade_usd: "100", daily_cap_usd: "250", approval_above_usd: "100", drawdown_kill_pct: "20", forecast_p_up_gte: "0.60" },
  },
];
