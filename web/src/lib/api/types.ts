export type Mode = "paper" | "live";
export type Severity = "info" | "warn" | "critical";
export type VerdictRating = "Buy" | "Overweight" | "Hold" | "Underweight" | "Sell" | "Skipped" | "Running" | "Failed";
export type TokenKind = "stock" | "stable" | "native" | "crypto";

export interface ApiErrorBody {
  error: { code: string; message: string };
}

export interface Candle {
  ts: string;
  o: string;
  h: string;
  l: string;
  c: string;
  v: string;
}

export interface Price {
  asset: string;
  venue: string;
  px: string;
  ts: string;
  source: string;
  stale: boolean;
  market_open?: boolean;
}

export interface History {
  asset: string;
  tf: string;
  candles: Candle[];
}

export interface FundingRow {
  venue: string;
  rate: string;
  oi: string;
  mark: string;
  index: string;
  ts: string;
}

export interface NewsItem {
  id: string;
  source: string;
  ts: string;
  title: string;
  url: string;
  tickers: string[];
}

export interface SodaxToken {
  symbol: string;
  name: string;
  kind: TokenKind;
  token_id: string;
  evm_address: string;
  decimals: number;
  tradable_quotes: string[];
}

export interface Tick {
  asset: string;
  venue: string;
  px: string;
  ts: string;
  src: string;
}

export interface Forecast {
  p_up: number;
  last: string;
  end_p5: string;
  end_p50: string;
  end_p95: string;
  low_p10: string;
  regime: "up" | "down" | "choppy";
  model: string;
  latency_ms: number;
}

export type ForecastBackend = "builtin_cpu" | "builtin_gpu" | "native" | "remote" | "off";
export type ForecastPreset = "fast" | "balanced" | "precise" | "custom";

export interface ForecastSettings {
  backend: ForecastBackend;
  url: string;
  token_set: boolean;
  preset: ForecastPreset;
  paths: number;
  max_context: number;
  watchlist: string[];
  tf: string;
}

export interface ForecastTest {
  reachable: boolean;
  device: string;
  latency_ms: number;
  p_up: number;
}

export interface PaperStats {
  days: number;
  trades: number;
  max_drawdown_pct: number;
  pnl: string;
}

export interface StrategySpec {
  assets: string[];
  venue: string;
  timeframe: string;
  indicators: Record<string, { type: string; params: Record<string, number> }>;
  entry: Record<string, unknown>;
  exit: Record<string, unknown>;
  sizing: { type: "risk_pct" | "fixed"; value: number };
  filters?: { forecast_p_up_gte?: number };
  require_committee: boolean;
}

export type StrategyStatus = "backtest" | "paper" | "live" | "stopped";

export interface Strategy {
  id: string;
  name: string;
  kind: "spec" | "python";
  spec?: StrategySpec;
  source?: string;
  status: StrategyStatus;
  mode: Mode;
  last_signal_at?: string;
  paper_stats?: PaperStats;
}

export type PythonMeta = Pick<StrategySpec, "assets" | "venue" | "timeframe" | "sizing" | "filters" | "require_committee">;

export type StrategyDraft =
  | { kind: "spec"; spec: StrategySpec }
  | { kind: "python"; spec: PythonMeta; source: string };

export interface CompiledDraft {
  draft: { kind: "spec"; spec: StrategySpec };
  valid: boolean;
  errors: ValidationError[];
}

export interface ValidationError {
  path: string;
  message: string;
}

export interface BacktestReport {
  trades: number;
  win_rate: number;
  pnl_pct: number;
  max_drawdown_pct: number;
  sharpe: number;
  equity: [string, number][];
  warnings: string[];
}

export interface Backtest {
  id: string;
  status: "running" | "done" | "failed";
  report?: BacktestReport;
}

export interface HerdrEvent {
  id: number;
  ts: string;
  source: string;
  type: string;
  severity: Severity;
  payload: Record<string, unknown>;
  cause_id: number | null;
  depth: number;
}

export interface CashBalance {
  asset: string;
  amount: string;
  decimals: number;
}

export interface Position {
  asset: string;
  qty: string;
  decimals: number;
  avg_cost: string;
  px: string;
  pnl: string;
}

export interface Portfolio {
  mode: Mode;
  cash: CashBalance[];
  positions: Position[];
  equity: string;
}

export type ActionType = "swap" | "limit_place" | "limit_move" | "limit_cancel" | "stock_swap" | "stock_limit";

export interface Action {
  type: ActionType;
  venue: "saucerswap" | "saucerswap_orderbook" | "sodax";
  asset_in: string;
  asset_out: string;
  amount: string;
  decimals: number;
  price?: string;
  stop?: string;
  target?: string;
  decision_id?: number;
  source: string;
}

// Executor ledger statuses (internal/executor/ledger/orders.go).
export type OrderStatus = "submitted" | "open" | "stale" | "filled" | "failed" | "cancelled" | "moved" | "denied" | "pending_approval" | "unknown";

export interface OrderWire {
  id: number;
  venue: Action["venue"];
  type: ActionType;
  side: "buy" | "sell";
  asset_in: string;
  asset_out: string;
  amount: string;
  decimals: number;
  price: string | null;
  status: OrderStatus;
  venue_ref: string | null;
  mode: Mode;
  decision_id: number | null;
  source: string;
  created_at: string;
}

export interface Order {
  id: string;
  mode: Mode;
  status: OrderStatus;
  action: Action;
  created_at: string;
  filled_px?: string;
  tx_id?: string;
}

export interface RiskCheck {
  name: string;
  passed: boolean;
  detail?: string;
}

export interface RiskResult {
  passed: boolean;
  failed_check?: string;
  reason?: string;
  checks: RiskCheck[];
}

export interface ProposeResult {
  result: "executed" | "pending_approval" | "denied";
  order_id?: string;
  approval_id?: string;
  risk: RiskResult;
}

export interface Approval {
  id: string;
  action: Action;
  decision_id: number;
  expires_at: string;
  reason?: string;
  risk?: RiskResult;
}

export interface LimitChange {
  id: number;
  key: string;
  old: string | null;
  new: string;
  by: string;
  status: string;
  created_at: string;
}

export interface Limits {
  limits: Record<string, string>;
  pending: LimitChange[];
}

export interface ModeState {
  current: Mode;
  pending?: Mode;
  paused?: boolean;
}

export interface GoLiveResult {
  current: Mode;
  warning: string;
  paper_stats: PaperStats;
}

export interface Wallet {
  account_id: string;
  evm_address: string;
  locked: boolean;
  created_via?: "imported" | "generated";
  balances?: Record<string, { amount: string; decimals: number }> | null;
}

export interface WalletBackup {
  version: number;
  evm_address: string;
  key_ciphertext: string;
  kdf_params: Record<string, unknown>;
}

export interface HcsRecord {
  seq: number;
  topic_id: string;
  tx_id: string;
  hashscan_url: string;
}

export interface Legend {
  legend: string;
  signal: "bullish" | "neutral" | "bearish";
  confidence: number;
  reasoning: string;
}

export interface Verdict {
  asset: string;
  verdict: VerdictRating;
  confidence: number;
  p_up: number | null;
  stop: string;
  target: string;
  legends: Legend[];
  bull_summary: string;
  bear_summary: string;
  decision_id: number;
  // A manager's explicit order: no committee ran, so confidence and p_up are not meaningful.
  manual?: boolean;
  size_usd?: string;
  // Set when a manual order breaks a limit the risk gate will enforce.
  note?: string;
}

export interface DecisionSummary {
  id: number;
  asset: string;
  verdict: VerdictRating;
  source: string;
  created_at: string;
  mode: Mode;
}

export interface AnalystReport {
  analyst: string;
  summary: string;
}

export interface DebateTurn {
  speaker: string;
  round: number;
  text: string;
}

export interface Decision {
  id: number;
  state: "running" | "failed" | "done";
  trigger: { type: string; event_id?: number; detail?: string };
  reports: AnalystReport[];
  debate: DebateTurn[];
  legends: Legend[];
  verdict: Verdict;
  action: Action | null;
  risk_result: RiskResult | null;
  hcs: HcsRecord[];
  forecast?: Forecast;
}

export type LlmType = "openai" | "anthropic";

export interface CommitteeVerdict {
  verdict: VerdictRating;
  confidence: number;
  stop: string;
  target: string;
  size_usd: string;
  rationale: string;
  bull_summary: string;
  bear_summary: string;
}

export interface WireRisk {
  passed: boolean;
  failed_check?: string;
  reason?: string;
  checks?: { name: string; passed: boolean; reason?: string }[];
}

export interface DecisionWire {
  id: number;
  trigger: { type?: string; source?: string; event_id?: number; payload?: Record<string, unknown> };
  source: string;
  asset: string;
  verdict: VerdictRating | null;
  reports: {
    analysts?: Record<string, string>;
    trader?: string;
    risk_team?: Record<string, string>;
    pm?: CommitteeVerdict;
    forecast?: Partial<Forecast> | null;
    reason?: string;
  } | null;
  debate: { round: number; side: string; text: string }[] | null;
  legends: Legend[] | null;
  action: (Action & { p_up?: string }) | null;
  risk_result: ({ result?: string; order_id?: number; mode?: Mode; risk?: WireRisk; error?: string }) | null;
  hcs: HcsRecord[] | null;
  created_at: string;
}

export interface LlmConnection {
  id: number;
  name: string;
  type: LlmType;
  base_url: string;
  extra_params: Record<string, unknown> | null;
  tls_mode: string;
  max_concurrency: number;
  daily_token_budget?: number;
  unlimited: boolean;
  has_key: boolean;
}

export type LlmModelsQuery = { connection_id: number } | { type: LlmType; base_url: string; api_key: string };

export interface LlmConnectionInput {
  name: string;
  type: LlmType;
  base_url: string;
  api_key: string;
  extra_params?: Record<string, unknown>;
  max_concurrency?: number;
  daily_token_budget?: number;
}

export type LlmRole = "default" | "deep" | "quick" | "chat" | "compiler";

export interface LlmRoleBinding {
  role: LlmRole;
  connection_id: number;
  model: string;
}

export interface LlmTestResult {
  tools: boolean;
  json: boolean;
  latency_ms: number;
  error?: string;
}

export interface AgentToken {
  id: string;
  name: string;
  client: "claude-code" | "codex" | "opencode";
  scopes: string[];
  created_at: string;
  last_used_at?: string;
  token?: string;
}

export interface ToolCall {
  id: string;
  name: string;
  args?: Record<string, unknown>;
  status: "running" | "done" | "error" | "stopped";
  result?: Record<string, unknown>;
}

export interface ChatProposal {
  action: Action;
  summary: string;
  decision_id?: number;
}

export type ChatEvent =
  | { event: "token"; data: { text: string } }
  | { event: "tool_call"; data: ToolCall }
  | { event: "verdict"; data: Verdict }
  | { event: "proposal"; data: ChatProposal }
  | { event: "done"; data: { session_id: string } }
  | { event: "error"; data: { code: string; message: string } };

export interface NetworkSettings {
  hedera_rpc: { url_masked: string; source: "user" | "env" | "default" };
  sodax_key_set: boolean;
}

export interface NetworkSettingsUpdate {
  hedera_rpc_url?: string;
  sodax_api_key?: string;
}

export interface AuthStatus {
  passphrase_set: boolean;
  setup_required: boolean;
}

export interface ExecuteResult {
  decision_id: number;
  proposal: ProposeResult;
}

export interface TelegramState {
  configured: boolean;
  chat_id: string | null;
}

export type HTokenKind = "stable" | "crypto" | "stock" | "index";

export interface HToken {
  symbol: string;
  address: string;
  decimals: number;
  kind: HTokenKind;
  source: string;
  price: string | number;
  stale: boolean;
}

export interface FundHolding {
  symbol: string;
  address: string;
  balance: string | number;
  valueUsd: string | number;
  weight: number;
}

export interface Fund {
  vault: string;
  name: string;
  symbol: string;
  manager: string;
  executor: string;
  uaid: string;
  decisionsTopic: string;
  navUsd: string | number;
  sharePriceUsd: string | number;
  paused: boolean;
  holdings: FundHolding[];
  pending: { depositUsdc: string | number; redeemShares: string | number; investors: number };
  lastSettle: { ts: string | number; tx: string } | null;
  hashscan: string;
}

export interface FundSummary {
  vault: string;
  name: string;
  symbol: string;
  navUsd: string | number;
}

export interface CreateFundInput {
  name: string;
  symbol: string;
  allowedAssets?: string[];
  tvlCap?: string;
  maxTradeBps?: number;
}
