"use client";

import { useMutation, useQuery, useQueryClient, type QueryKey } from "@tanstack/react-query";
import { api, ApiError } from "./client";
import type {
  NetworkSettings,
  NetworkSettingsUpdate,
  Action,
  AgentToken,
  Approval,
  Backtest,
  DecisionSummary,
  Decision,
  Equity,
  Forecast,
  ForecastSettings,
  ForecastTest,
  FundingRow,
  GoLiveResult,
  HerdrEvent,
  History,
  Limits,
  LlmConnection,
  LlmRoles,
  LlmTestResult,
  ModeState,
  NewsItem,
  Order,
  Portfolio,
  Price,
  ProposeResult,
  SodaxToken,
  Strategy,
  StrategyDraft,
  TokenKind,
  ValidationError,
  Wallet,
} from "./types";

const qs = (params: Record<string, string | number | undefined>) => {
  const entries = Object.entries(params).filter(([, v]) => v !== undefined && v !== "") as [string, string][];
  return entries.length ? `?${new URLSearchParams(entries)}` : "";
};

const POLL_FAST = 5_000;
const POLL_SLOW = 15_000;

export const keys = {
  mode: ["mode"] as const,
  wallet: ["wallet"] as const,
  portfolio: ["portfolio"] as const,
  orders: ["orders"] as const,
  approvals: ["approvals"] as const,
  limits: ["limits"] as const,
  decisions: ["decisions"] as const,
  events: ["events"] as const,
  strategies: ["strategies"] as const,
  llm: ["llm"] as const,
  agentTokens: ["agent-tokens"] as const,
  network: ["network-settings"] as const,
};

export function useTokens(kind?: TokenKind) {
  return useQuery({
    queryKey: ["tokens", kind ?? "all"],
    queryFn: ({ signal }) => api<{ tokens: SodaxToken[] }>("marketdata", `/sodax/tokens${qs({ kind })}`, { signal }).then((r) => r.tokens),
    staleTime: Infinity,
  });
}

export function usePrice(asset: string) {
  return useQuery({
    queryKey: ["price", asset],
    queryFn: ({ signal }) => api<Price>("marketdata", `/price${qs({ asset })}`, { signal }),
    refetchInterval: POLL_SLOW,
  });
}

export function useHistory(asset: string, tf = "1h") {
  return useQuery({
    queryKey: ["history", asset, tf],
    queryFn: ({ signal }) => api<History>("marketdata", `/history${qs({ asset, tf })}`, { signal }),
  });
}

async function fetchForecast(history: History, signal: AbortSignal): Promise<Forecast> {
  try {
    return await api<Forecast>("forecast", `/forecast/latest${qs({ asset: history.asset, tf: history.tf })}`, { signal });
  } catch (err) {
    if (!(err instanceof ApiError && err.status === 404)) throw err;
    return api<Forecast>("forecast", "/forecast", {
      signal,
      body: { asset: history.asset, tf: history.tf, candles: history.candles.slice(-512), horizon: 24, temperature: 1.0, top_p: 0.9 },
    });
  }
}

export function useForecast(history: History | undefined) {
  return useQuery({
    queryKey: ["forecast", history?.asset, history?.candles.at(-1)?.ts],
    enabled: !!history?.candles.length,
    retry: false,
    queryFn: ({ signal }) => fetchForecast(history!, signal),
  });
}

export function useForecastSettings() {
  return useQuery({ queryKey: ["forecast-settings"], queryFn: ({ signal }) => api<ForecastSettings>("orchestrator", "/forecast/settings", { signal }) });
}

export const useSaveForecastSettings = () =>
  useInvalidating(
    (body: Omit<ForecastSettings, "token_set"> & { token?: string }) => api<ForecastSettings>("orchestrator", "/forecast/settings", { method: "PUT", body }),
    [["forecast-settings"], ["forecast"]],
  );

export const useTestForecast = () => useMutation({ mutationFn: () => api<ForecastTest>("orchestrator", "/forecast/settings/test", { body: {} }) });

export function useFunding(symbol: string) {
  return useQuery({
    queryKey: ["funding", symbol],
    queryFn: ({ signal }) => api<{ rows: FundingRow[] }>("marketdata", `/funding${qs({ symbol })}`, { signal }).then((r) => r.rows),
  });
}

export function useNews(asset?: string) {
  return useQuery({
    queryKey: ["news", asset],
    queryFn: ({ signal }) => api<{ items: NewsItem[] }>("marketdata", `/news${qs({ asset })}`, { signal }).then((r) => r.items),
  });
}

export function useEquity(ticker: string, enabled: boolean) {
  return useQuery({
    queryKey: ["equity", ticker],
    enabled,
    queryFn: ({ signal }) => api<Equity>("marketdata", `/equity${qs({ ticker })}`, { signal }),
  });
}

export function useMode() {
  return useQuery({ queryKey: keys.mode, queryFn: ({ signal }) => api<ModeState>("executor", "/mode", { signal }), refetchInterval: POLL_SLOW });
}

export function useWallet() {
  return useQuery({ queryKey: keys.wallet, queryFn: ({ signal }) => api<Wallet>("executor", "/wallet", { signal }), retry: 1 });
}

export function usePortfolio(mode?: string) {
  return useQuery({
    queryKey: [...keys.portfolio, mode],
    queryFn: ({ signal }) => api<Portfolio>("executor", `/portfolio${qs({ mode })}`, { signal }),
    refetchInterval: POLL_SLOW,
  });
}

export function useOrders(status?: string) {
  return useQuery({
    queryKey: [...keys.orders, status],
    queryFn: ({ signal }) => api<{ orders: Order[] }>("executor", `/orders${qs({ status })}`, { signal }).then((r) => r.orders),
    refetchInterval: POLL_FAST,
  });
}

export function useApprovals() {
  return useQuery({
    queryKey: keys.approvals,
    queryFn: ({ signal }) => api<{ approvals: Approval[] }>("executor", "/approvals?status=pending", { signal }).then((r) => r.approvals),
    refetchInterval: POLL_FAST,
  });
}

export function useLimits() {
  return useQuery({ queryKey: keys.limits, queryFn: ({ signal }) => api<Limits>("executor", "/limits", { signal }) });
}

export function useDecisions(asset?: string) {
  return useQuery({
    queryKey: [...keys.decisions, asset],
    queryFn: ({ signal }) => api<{ decisions: DecisionSummary[] }>("orchestrator", `/decisions${qs({ asset, limit: 50 })}`, { signal }).then((r) => r.decisions),
    refetchInterval: POLL_SLOW,
  });
}

export function useDecision(id: string) {
  return useQuery({
    queryKey: [...keys.decisions, "detail", id],
    enabled: !!id && id !== "_",
    queryFn: ({ signal }) => api<Decision>("orchestrator", `/decisions/${id}`, { signal }),
  });
}

export function useEventLog() {
  return useQuery({
    queryKey: keys.events,
    queryFn: ({ signal }) => api<{ events: HerdrEvent[] }>("strategy", "/events?limit=50", { signal }).then((r) => r.events),
  });
}

export function useStrategies() {
  return useQuery({
    queryKey: keys.strategies,
    queryFn: ({ signal }) => api<{ strategies: Strategy[] }>("strategy", "/strategies", { signal }).then((r) => r.strategies),
  });
}

export function useBacktest(id: string | null) {
  return useQuery({
    queryKey: ["backtest", id],
    enabled: !!id,
    queryFn: ({ signal }) => api<Backtest>("strategy", `/backtest/${id}`, { signal }),
    refetchInterval: (q) => (q.state.data?.status === "running" ? 1_000 : false),
  });
}

export function useLlmConnections() {
  return useQuery({
    queryKey: keys.llm,
    queryFn: ({ signal }) => api<{ connections: LlmConnection[] }>("orchestrator", "/llm/connections", { signal }).then((r) => r.connections),
  });
}

export function useLlmRoles() {
  return useQuery({ queryKey: [...keys.llm, "roles"], queryFn: ({ signal }) => api<LlmRoles>("orchestrator", "/llm/roles", { signal }) });
}

export function useAgentTokens() {
  return useQuery({
    queryKey: keys.agentTokens,
    queryFn: ({ signal }) => api<{ tokens: AgentToken[] }>("orchestrator", "/agent-tokens", { signal }).then((r) => r.tokens),
  });
}

function useInvalidating<TVars, TData>(fn: (v: TVars) => Promise<TData>, invalidate: QueryKey[]) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSettled: () => Promise.all(invalidate.map((queryKey) => qc.invalidateQueries({ queryKey }))),
  });
}

export const usePropose = () =>
  useInvalidating((action: Action) => api<ProposeResult>("executor", "/propose", { body: action }), [keys.orders, keys.approvals, keys.portfolio, keys.events]);

export const useDecideApproval = () =>
  useInvalidating(
    ({ id, approve }: { id: string; approve: boolean }) => api<{ result: string }>("executor", `/approvals/${id}`, { body: { approve } }),
    [keys.approvals, keys.orders, keys.portfolio],
  );

export const useCancelOrder = () => useInvalidating((id: string) => api<{ order: Order }>("executor", `/orders/${id}/cancel`, { body: {} }), [keys.orders]);

export const usePause = () => useInvalidating(() => api<{ paused: boolean }>("executor", "/pause", { body: {} }), [keys.mode, keys.orders]);
export const useResume = () => useInvalidating(() => api<{ paused: boolean }>("executor", "/resume", { body: {} }), [keys.mode]);

export const useGoLive = () =>
  useInvalidating((confirmation: string) => api<GoLiveResult>("executor", "/mode", { body: { mode: "live", confirmation } }), [keys.mode, keys.portfolio]);

export const useBackToPaper = () => useInvalidating(() => api<GoLiveResult>("executor", "/mode", { body: { mode: "paper" } }), [keys.mode, keys.portfolio]);

export const useChangeLimits = () =>
  useInvalidating((changes: Record<string, string>) => api<Limits>("executor", "/limits", { body: { changes, by: "user" } }), [keys.limits]);

export const useConfirmLimit = () => useInvalidating((id: string) => api<Limits>("executor", `/limits/pending/${id}/confirm`, { body: {} }), [keys.limits]);

export const useDraftStrategy = () => useMutation({ mutationFn: (prompt: string) => api<StrategyDraft>("strategy", "/strategies/draft", { body: { prompt } }) });

export const useValidateStrategy = () =>
  useMutation({ mutationFn: (draft: StrategyDraft) => api<{ valid: boolean; errors: ValidationError[] }>("strategy", "/strategies/validate", { body: draft }) });

export const useRunBacktest = () =>
  useMutation({ mutationFn: (body: { strategy: StrategyDraft; from: string; to: string }) => api<{ id: string }>("strategy", "/backtest", { body }) });

export const useCreateStrategy = () =>
  useInvalidating((body: StrategyDraft & { name: string }) => api<Strategy>("strategy", "/strategies", { body }), [keys.strategies]);

export const useStopStrategy = () => useInvalidating((id: string) => api<Strategy>("strategy", `/strategies/${id}`, { method: "DELETE" }), [keys.strategies]);

export const useAddLlmConnection = () =>
  useInvalidating((body: { provider: string; base_url: string; api_key: string }) => api<LlmConnection>("orchestrator", "/llm/connections", { body }), [keys.llm]);

export const useTestLlmConnection = () =>
  useInvalidating((id: string) => api<LlmTestResult>("orchestrator", `/llm/connections/${id}/test`, { body: {} }), [keys.llm]);

export const useSaveLlmRoles = () => useInvalidating((roles: LlmRoles) => api<LlmRoles>("orchestrator", "/llm/roles", { body: roles }), [keys.llm]);

export const useCreateAgentToken = () =>
  useInvalidating((body: Pick<AgentToken, "name" | "client" | "scopes">) => api<AgentToken>("orchestrator", "/agent-tokens", { body }), [keys.agentTokens]);

export const useRevokeAgentToken = () =>
  useInvalidating((id: string) => api<{ ok: boolean }>("orchestrator", `/agent-tokens/${id}`, { method: "DELETE" }), [keys.agentTokens]);

export const useImportWallet = () =>
  useInvalidating((body: { private_key: string; passphrase: string }) => api<Wallet>("executor", "/wallet/import", { body }), [keys.wallet]);

export const useGenerateWallet = () =>
  useInvalidating((body: { passphrase: string }) => api<Wallet & { backup: string }>("executor", "/wallet/generate", { body }), [keys.wallet]);

export const useUnlockWallet = () => useInvalidating((passphrase: string) => api<Wallet>("executor", "/wallet/unlock", { body: { passphrase } }), [keys.wallet]);

export const useAssociateTokens = () =>
  useMutation({ mutationFn: (tokens: string[]) => api<{ associated: string[]; tx_id: string }>("executor", "/wallet/associate", { body: { tokens } }) });

export const useConnectTelegram = () =>
  useMutation({ mutationFn: (bot_token: string) => api<{ chat_id: string; test_sent: boolean }>("orchestrator", "/integrations/telegram", { body: { bot_token } }) });

export const useLogin = () => useMutation({ mutationFn: (passphrase: string) => api<{ ok: boolean }>("orchestrator", "/auth/login", { body: { passphrase } }) });

export const useSetupPassphrase = () => useMutation({ mutationFn: (passphrase: string) => api<{ ok: boolean }>("orchestrator", "/auth/setup", { body: { passphrase } }) });

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<{ ok: boolean }>("orchestrator", "/auth/logout", { body: {} }),
    onSuccess: () => qc.clear(),
  });
}

export const useExecuteDecision = () =>
  useInvalidating((id: number) => api<ProposeResult>("orchestrator", `/decisions/${id}/execute`, { body: {} }), [keys.orders, keys.approvals, keys.portfolio, keys.decisions]);

export function useNetworkSettings() {
  return useQuery({ queryKey: keys.network, queryFn: ({ signal }) => api<NetworkSettings>("executor", "/settings/network", { signal }) });
}

export const useSaveNetworkSettings = () =>
  useInvalidating((body: NetworkSettingsUpdate) => api<NetworkSettings>("executor", "/settings/network", { method: "PUT", body }), [keys.network]);
