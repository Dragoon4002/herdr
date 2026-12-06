"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryKey } from "@tanstack/react-query";
import { toFund, toFundSummaries, toHTokens, toSettle } from "./normalize";
import type { StoredMessage } from "@/lib/chat-history";
import { toDecision } from "@/lib/decision";
import { toOrder } from "@/lib/orders";
import { api, ApiError } from "./client";
import type {
  CreateFundInput,
  Fund,
  TelegramState,
  ExecuteResult,
  AuthStatus,
  NetworkSettings,
  NetworkSettingsUpdate,
  Action,
  AgentToken,
  Approval,
  Backtest,
  CompiledDraft,
  DecisionSummary,
  DecisionWire,
  HcsRecord,
  Forecast,
  ForecastSettings,
  ForecastTest,
  FundingRow,
  GoLiveResult,
  HerdrEvent,
  History,
  LimitChange,
  Limits,
  LlmConnection,
  LlmConnectionInput,
  LlmModelsQuery,
  LlmRoleBinding,
  LlmTestResult,
  ModeState,
  NewsItem,
  Order,
  OrderWire,
  Portfolio,
  Price,
  ProposeResult,
  SodaxToken,
  Strategy,
  StrategyDraft,
  StrategySpec,
  TokenKind,
  ValidationError,
  Wallet,
  WalletBackup,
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
  telegram: ["telegram"] as const,
  fund: ["fund"] as const,
  chats: ["chats"] as const,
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

export function useForecast(history: History | undefined) {
  return useQuery({
    queryKey: ["forecast", history?.asset, history?.candles.at(-1)?.ts],
    enabled: !!history?.candles.length,
    retry: false,
    queryFn: ({ signal }) => api<Forecast>("orchestrator", `/forecast/latest${qs({ asset: history!.asset, tf: history!.tf })}`, { signal }),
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
    refetchInterval: POLL_FAST,
  });
}

export function useOrders(status?: string) {
  return useQuery({
    queryKey: [...keys.orders, status],
    queryFn: ({ signal }) => api<{ orders: OrderWire[] }>("executor", `/orders${qs({ status })}`, { signal }).then((r) => r.orders.map(toOrder)),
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
    queryFn: ({ signal }) =>
      api<{ decisions: DecisionSummary[] }>("orchestrator", `/decisions${qs({ asset, limit: 50 })}`, { signal }).then((r) =>
        r.decisions.map((d) => ({ ...d, verdict: d.verdict ?? "Running" })),
      ),
    refetchInterval: POLL_SLOW,
  });
}

// A running decision is polled so the page settles even if the stream drops the run's last event.
export function useDecision(id: string) {
  return useQuery({
    queryKey: [...keys.decisions, "detail", id],
    enabled: !!id && id !== "_",
    queryFn: ({ signal }) => api<DecisionWire>("orchestrator", `/decisions/${id}`, { signal }).then(toDecision),
    refetchInterval: (q) => (q.state.data?.state === "running" ? POLL_FAST : false),
  });
}

export function useHcsRecords(decisionId: number) {
  return useQuery({
    queryKey: [...keys.decisions, "hcs", decisionId],
    queryFn: ({ signal }) => api<{ records: HcsRecord[] }>("executor", `/decisions/hcs${qs({ decision_id: decisionId })}`, { signal }).then((r) => r.records ?? []),
  });
}

const MIRROR_PAGE = 100;
type MirrorMessage = { consensus_timestamp: string; sequence_number: number; message: string };

// The relay posts each verdict to the fund's decisions topic, so the receipt lives on the mirror node, not in our DB.
export function useDecisionMessage(decisionId: number) {
  const fund = useFund().data;
  const topic = fund?.decisionsTopic ?? "";
  const network = fund?.hashscan.split("/").pop() || "testnet";
  return useQuery({
    queryKey: ["hcs-message", topic, decisionId],
    enabled: !!topic,
    queryFn: async ({ signal }): Promise<HcsRecord | null> => {
      const res = await fetch(`https://${network}.mirrornode.hedera.com/api/v1/topics/${topic}/messages?limit=${MIRROR_PAGE}&order=desc`, { signal });
      const { messages = [] } = (await res.json()) as { messages?: MirrorMessage[] };
      const hit = messages.find((m) => {
        try {
          const msg = JSON.parse(atob(m.message)) as { t?: string; id?: string };
          return msg.t === "decision" && msg.id === String(decisionId);
        } catch {
          return false;
        }
      });
      return hit ? { seq: hit.sequence_number, topic_id: topic, tx_id: hit.consensus_timestamp, hashscan_url: `${fund!.hashscan}/transaction/${hit.consensus_timestamp}` } : null;
    },
    refetchInterval: (q) => (q.state.data ? false : 10_000),
  });
}

export function useEventLog() {
  return useQuery({
    queryKey: keys.events,
    queryFn: ({ signal }) => api<{ events: HerdrEvent[] }>("strategy", "/events?latest=1&limit=200", { signal }).then((r) => r.events),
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
  return useQuery({
    queryKey: [...keys.llm, "roles"],
    queryFn: ({ signal }) => api<{ roles: LlmRoleBinding[] }>("orchestrator", "/llm/roles", { signal }).then((r) => r.roles),
  });
}

// Own key root so connection invalidations don't re-list every provider.
export function useLlmModels(query: LlmModelsQuery | null) {
  return useQuery<string[]>({
    queryKey: ["llm-models", query],
    enabled: !!query,
    retry: false,
    placeholderData: keepPreviousData,
    staleTime: 5 * 60_000,
    queryFn: ({ signal }) => api<{ models: { id: string }[] }>("orchestrator", "/llm/models", { body: query, signal }).then((r) => r.models.map((m) => m.id)),
  });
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
  useInvalidating((changes: Record<string, string>) => api<{ applied: Record<string, string>; pending: LimitChange[] }>("executor", "/limits", { body: { changes, by: "user" } }), [keys.limits]);

export const useConfirmLimit = () => useInvalidating((id: number) => api<LimitChange>("executor", `/limits/pending/${id}/confirm`, { body: {} }), [keys.limits]);

// The draft response carries valid/errors; the strict strategy API rejects them, so only {kind, spec} becomes the draft.
export const useDraftStrategy = () =>
  useMutation({
    mutationFn: async (prompt: string): Promise<CompiledDraft> => {
      const res = await api<{ spec: StrategySpec; valid: boolean; errors?: ValidationError[] }>("orchestrator", "/strategies/draft", { body: { prompt } });
      return { draft: { kind: "spec", spec: res.spec }, valid: res.valid, errors: res.errors ?? [] };
    },
  });

export const useValidateStrategy = () =>
  useMutation({ mutationFn: (draft: StrategyDraft) => api<{ valid: boolean; errors: ValidationError[] }>("strategy", "/strategies/validate", { body: draft }) });

export const useRunBacktest = () =>
  useMutation({ mutationFn: (body: { strategy: StrategyDraft; from: string; to: string }) => api<{ id: string }>("strategy", "/backtest", { body }) });

export const useCreateStrategy = () =>
  useInvalidating((body: StrategyDraft & { name: string }) => api<Strategy>("strategy", "/strategies", { body }), [keys.strategies]);

export const useStopStrategy = () => useInvalidating((id: string) => api<Strategy>("strategy", `/strategies/${id}`, { method: "DELETE" }), [keys.strategies]);

export const useAddLlmConnection = () =>
  useInvalidating((body: LlmConnectionInput) => api<{ id: number }>("orchestrator", "/llm/connections", { body }), [keys.llm]);

export const useTestLlmConnection = () =>
  useMutation({ mutationFn: ({ id, model }: { id: number; model: string }) => api<LlmTestResult>("orchestrator", `/llm/connections/${id}/test`, { body: { model } }) });

export const useSaveLlmRoles = () =>
  useInvalidating(
    (bindings: LlmRoleBinding[]) => Promise.all(bindings.map((body) => api<LlmRoleBinding>("orchestrator", "/llm/roles", { body }))),
    [keys.llm],
  );

export const useCreateAgentToken = () =>
  useInvalidating((body: Pick<AgentToken, "name" | "client" | "scopes">) => api<AgentToken>("orchestrator", "/agent-tokens", { body }), [keys.agentTokens]);

export const useRevokeAgentToken = () =>
  useInvalidating((id: string) => api<{ ok: boolean }>("orchestrator", `/agent-tokens/${id}`, { method: "DELETE" }), [keys.agentTokens]);

export const useImportWallet = () =>
  useInvalidating((body: { private_key: string; passphrase: string }) => api<Wallet>("executor", "/wallet/import", { body }), [keys.wallet]);

export const useGenerateWallet = () =>
  useInvalidating((body: { passphrase: string }) => api<Wallet & { backup: WalletBackup }>("executor", "/wallet/generate", { body }), [keys.wallet]);

export const useUnlockWallet = () => useInvalidating((passphrase: string) => api<Wallet>("executor", "/wallet/unlock", { body: { passphrase } }), [keys.wallet]);

export function useTelegram() {
  return useQuery({ queryKey: keys.telegram, queryFn: ({ signal }) => api<TelegramState>("strategy", "/integrations/telegram", { signal }) });
}

export const useSaveTelegram = () =>
  useInvalidating((body: { bot_token: string; chat_id: string }) => api<TelegramState>("strategy", "/integrations/telegram", { method: "PUT", body }), [keys.telegram]);

export const useLogin = () => useMutation({ mutationFn: (passphrase: string) => api<void>("orchestrator", "/auth/login", { body: { passphrase } }) });

export const useSetupPassphrase = () =>
  useMutation({ mutationFn: (body: { passphrase: string; setup_code: string }) => api<void>("orchestrator", "/auth/setup", { body }) });

export function useAuthStatus() {
  return useQuery({ queryKey: ["auth-status"], queryFn: ({ signal }) => api<AuthStatus>("orchestrator", "/auth/status", { signal }) });
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>("orchestrator", "/auth/logout", { body: {} }),
    onSuccess: () => qc.clear(),
  });
}

export const useRunCommittee = () =>
  useInvalidating(
    ({ asset, kind }: { asset: string; kind: "crypto" | "stock" }) =>
      api<{ accepted: boolean }>("orchestrator", "/trigger", { body: { asset, kind, skip_filter: true, act: false } }),
    [keys.events, keys.decisions],
  );

export const useExecuteDecision = () =>
  useInvalidating(({ id, skipRisk = false }: { id: number; skipRisk?: boolean }) => api<ExecuteResult>("orchestrator", `/decisions/${id}/execute`, { body: { skip_risk: skipRisk } }), [keys.orders, keys.approvals, keys.portfolio, keys.decisions]);

export function useNetworkSettings() {
  return useQuery({ queryKey: keys.network, queryFn: ({ signal }) => api<NetworkSettings>("executor", "/settings/network", { signal }) });
}

// A manager with no fund yet gets 404 from /fund; the page shows the create wizard instead of an error.
export function useFund() {
  return useQuery({
    queryKey: keys.fund,
    queryFn: ({ signal }) =>
      api<Record<string, unknown>>("executor", "/fund", { signal }).then(toFund).catch((err: unknown) => {
        if (err instanceof ApiError && err.status === 404) return null;
        throw err;
      }),
    refetchInterval: POLL_SLOW,
  });
}

export function useFunds() {
  return useQuery({ queryKey: [...keys.fund, "list"], queryFn: ({ signal }) => api<unknown>("executor", "/funds", { signal }).then(toFundSummaries) });
}

export function useHTokens() {
  return useQuery({ queryKey: ["htokens"], queryFn: ({ signal }) => api<unknown>("marketdata", "/htokens", { signal }).then(toHTokens), refetchInterval: POLL_SLOW });
}

// The executor rejects unknown fields and answers with the new vault's ids only, so map both ways here.
export const useCreateFund = () =>
  useInvalidating(
    ({ name, symbol, allowedAssets, tvlCap, maxTradeBps }: CreateFundInput) =>
      api<Record<string, unknown>>("executor", "/fund", {
        body: { name, symbol, allowed_assets: allowedAssets, tvl_cap_usdc: tvlCap, max_trade_bps: maxTradeBps },
      }).then((r) => toFund({ name, symbol, ...r })),
    [keys.fund, keys.events],
  );
export const useSettleFund = () => useInvalidating(() => api<Record<string, unknown>>("executor", "/fund/settle", { body: {} }).then(toSettle), [keys.fund, keys.events]);
export const useSetActiveFund = () => useInvalidating((vault: string) => api<unknown>("executor", "/fund/active", { body: { vault } }), [keys.fund]);

export interface InvestorTx {
  investor: string;
  allowed: boolean;
  tx_hash: string;
  tx_url: string;
}

const investorKeys = [...keys.fund, "investors"];

export function useFundInvestors() {
  return useQuery({
    queryKey: investorKeys,
    queryFn: ({ signal }) => api<{ vault: string; investors: string[] }>("executor", "/fund/investors", { signal }).then((r) => r.investors ?? []),
  });
}

export const useSetInvestor = () =>
  useInvalidating(
    ({ address, allowed }: { address: string; allowed: boolean }) =>
      allowed
        ? api<InvestorTx>("executor", "/fund/investors", { body: { address } })
        : api<InvestorTx>("executor", `/fund/investors/${address}`, { method: "DELETE" }),
    [investorKeys, keys.events],
  );

export const useSaveNetworkSettings = () =>
  useInvalidating((body: NetworkSettingsUpdate) => api<NetworkSettings>("executor", "/settings/network", { method: "PUT", body }), [keys.network]);

export interface ChatSession {
  id: string;
  title: string;
  updated_at: string;
  messages: number;
}

export function useChatSessions() {
  return useQuery({
    queryKey: keys.chats,
    queryFn: ({ signal }) => api<{ sessions: ChatSession[] }>("orchestrator", "/sessions?limit=30", { signal }).then((r) => r.sessions),
  });
}

export function useChatHistory(id?: string) {
  return useQuery({
    queryKey: [...keys.chats, id],
    enabled: !!id,
    staleTime: Infinity,
    queryFn: ({ signal }) => api<{ messages: StoredMessage[] }>("orchestrator", `/sessions/${id}/messages`, { signal }).then((r) => r.messages),
  });
}
