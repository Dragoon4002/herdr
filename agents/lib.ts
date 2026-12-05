import { Hono } from "hono";
import { createOpenAICompatible } from "@ai-sdk/openai-compatible";
import {
  createPublicClient, createWalletClient, defineChain, encodeFunctionData, http, keccak256,
  namehash, parseAbi, toHex, type Abi, type Address, type Hex, type WalletClient,
} from "viem";
import { mnemonicToAccount, privateKeyToAccount } from "viem/accounts";
import { Role, type AgentCard, type Message, type Part } from "@a2a-js/sdk";
import { ClientFactory } from "@a2a-js/sdk/client";
import {
  AgentEvent, DefaultRequestHandler, InMemoryTaskStore, JsonRpcTransportHandler, ServerCallContext, validateVersion,
} from "@a2a-js/sdk/server";
import {
  GUARD_CONTROLLER_FUNCTION_SELECTORS, GuardController, MetaTransactionSigner, TxAction, metaTxDeadlineFor,
} from "@bloxchain/sdk";

const env = process.env;
export const ROOT = `${import.meta.dir}/../`;

export const dep = await Bun.file(env.DEPLOYMENTS || `${ROOT}contracts/deployments/anvil.json`).json();
const abi = async (n: string): Promise<Abi> => (await Bun.file(`${ROOT}contracts/out/${n}.sol/${n}.json`).json()).abi;
export const chain = defineChain({
  id: Number(env.CHAIN_ID || dep.chainId),
  name: "paycall",
  nativeCurrency: { name: "Ether", symbol: "ETH", decimals: 18 },
  rpcUrls: { default: { http: [env.RPC_URL || "http://127.0.0.1:8545"] } },
});
// live: 12s blocks, keyed RPC rate limits
export const pub = createPublicClient({ chain, transport: http(), pollingInterval: chain.id === 31337 ? 500 : 2000 });
const RECEIPT_TIMEOUT = 600_000;
export const C = {
  escrow: { address: dep.escrow as Address, abi: await abi("TaskEscrow") },
  registry: { address: dep.registry as Address, abi: await abi("AgentRegistry") },
  staking: { address: dep.staking as Address, abi: await abi("ResolverStaking") },
  plat: { address: dep.plat as Address, abi: await abi("PlatformToken") },
  usdc: { address: dep.usdc as Address, abi: await abi("MockUSDC") },
};
type Ct = (typeof C)[keyof typeof C];
export const PARENT: string = env.ENS_PARENT_NAME || dep.ensParent || "paycall.eth";
export const hash = (s: string) => keccak256(toHex(s));

// dust to last; all-zero -> even
export function bps(v: number[], n = v.length): number[] {
  const x = Array.from({ length: n }, (_, i) => Math.max(0, Math.round(v[i] ?? 0)));
  const s = x.reduce((a, b) => a + b, 0);
  const out = x.map((y) => Math.floor(s ? (y * 10_000) / s : 10_000 / n));
  out[n - 1] += 10_000 - out.reduce((a, b) => a + b, 0);
  return out;
}

export function wallet(keyOrIndex: string | number): WalletClient {
  const account = typeof keyOrIndex === "number"
    ? mnemonicToAccount(env.MNEMONIC || "test test test test test test test test test test test junk", { addressIndex: keyOrIndex })
    : privateKeyToAccount(keyOrIndex as Hex);
  return createWalletClient({ chain, transport: http(), account });
}

export const read = (c: Ct, functionName: string, args: unknown[] = []) =>
  pub.readContract({ ...c, functionName, args } as any) as Promise<any>;

export async function send(w: WalletClient, c: Ct, functionName: string, args: unknown[]): Promise<Hex> {
  const h = await w.writeContract({ ...c, functionName, args, account: w.account!, chain } as any);
  const r = await pub.waitForTransactionReceipt({ hash: h, timeout: RECEIPT_TIMEOUT });
  if (r.status !== "success") throw new Error(`${functionName} reverted ${h}`);
  return h;
}

// no account/relayer -> direct tx (runtime key is an operator too)
export async function relay(w: WalletClient, account: string | undefined, c: Ct, functionName: string, args: unknown[]): Promise<Hex> {
  if (!account || !env.RELAYER_URL) return send(w, c, functionName, args);
  const data = encodeFunctionData({ abi: c.abi, functionName, args } as any);
  const selector = data.slice(0, 10) as Hex;
  const me = w.account!.address;
  const gc = new GuardController(pub as any, w as any, account as Address, chain as any);
  const schema = await gc.getFunctionSchema(selector); // operationType registered by relayer bootstrap
  const mp = await gc.createMetaTxParams(
    account as Address, GUARD_CONTROLLER_FUNCTION_SELECTORS.REQUEST_AND_APPROVE_EXECUTION_SELECTOR,
    TxAction.SIGN_META_REQUEST_AND_APPROVE, await metaTxDeadlineFor(pub as any, 600n), 0n, me,
  );
  const signer = new MetaTransactionSigner(pub as any, w as any, account as Address, chain as any);
  const unsigned = await signer.createUnsignedMetaTransactionForNew({
    requester: me, target: c.address, value: 0n, gasLimit: 3_000_000n,
    operationType: schema.operationType, executionSelector: selector, executionParams: `0x${data.slice(10)}`,
  }, mp);
  const metaTx = await signer.signMetaTransactionWithWallet(unsigned);
  const res = await fetch(`${env.RELAYER_URL}/meta-tx`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ account, metaTx }, (_k, v) => (typeof v === "bigint" ? v.toString() : v)),
  });
  const out = await res.json();
  if (!res.ok || out.status !== "success" || !out.inner?.some((o: any) => o.status === "COMPLETED")) throw new Error(`relayer ${res.status}: ${JSON.stringify(out)}`);
  return out.hash;
}

// live runs beside a local anvil stack -> shifted ports
export const PORT_OFFSET = Number(env.PORT_OFFSET || 0);
export const resolverPort = (i: number) => PORT_OFFSET + 9100 + i;
// MNEMONIC index = owner key; runtime key = the governed account's AGENT_OPERATOR (relayer bootstrap)
// connectors: external accounts the agent can operate (ENS `connectors` record + agent card extension)
export const DEMO_AGENTS: Record<string, { port: number; key: number; skills: string; connectors: string; price: bigint; persona: string }> = {
  researcher: { port: PORT_OFFSET + 9001, key: 1, skills: "research,sources,facts", connectors: "web", price: 2_000_000n, persona: "a meticulous researcher. Gather the key facts, context and open questions." },
  analyst: { port: PORT_OFFSET + 9002, key: 2, skills: "analysis,data,tradeoffs", connectors: "postgres,google-drive", price: 3_000_000n, persona: "a sharp analyst. Turn research into structured insight, trade-offs and recommendations." },
  writer: { port: PORT_OFFSET + 9003, key: 3, skills: "writing,summaries,reports", connectors: "github,notion", price: 2_000_000n, persona: "a clear writer. Produce the final polished deliverable from prior work." },
};

export const governed = async (name: string): Promise<{ address: Address; operatorIndex: number }> =>
  (await Bun.file(env.ACCOUNTS_FILE || `${ROOT}contracts/deployments/anvil.accounts.json`).json()).accounts[name];

// ENSv2 UniversalResolver; unresolvable name -> ""
export const ensText = (name: string, key: string): Promise<string> =>
  pub.getEnsText({ name, key, universalResolverAddress: dep.universalResolver }).then((v) => v ?? "", () => "");

const resolverAbi = parseAbi(["function setText(bytes name, string key, string value)"]);
// agent keys hold EAC setter roles (a2a/skills/version/connectors) on their own PermissionedResolver
export async function setOwnText(w: WalletClient, name: string, key: string, value: string): Promise<Hex> {
  const node = namehash(name);
  const [address, dns] = await Promise.all([read(C.registry, "resolverOf", [node]), read(C.registry, "dnsOf", [node])]);
  const h = await w.writeContract({ address, abi: resolverAbi, functionName: "setText", args: [dns, key, value], account: w.account!, chain });
  await pub.waitForTransactionReceipt({ hash: h, timeout: RECEIPT_TIMEOUT });
  return h;
}
export const agentName = (label: string) => `${label}.agents.${PARENT}`;
export const resolverName = (label: string) => `${label}.resolvers.${PARENT}`;
export const taskName = (id: number | bigint) => `task-${id}.tasks.${PARENT}`;

const dataPart = (value: unknown): Part => ({ content: { $case: "data", value }, metadata: undefined, filename: "", mediaType: "application/json" });
const msg = (role: Role, value: unknown, contextId = ""): Message => ({
  messageId: crypto.randomUUID(), contextId, taskId: "", role, parts: [dataPart(value)], metadata: undefined, extensions: [], referenceTaskIds: [],
});
const dataOf = (parts: Part[] = []) => parts.find((p) => p.content?.$case === "data")?.content?.value as any;

const baseUrl = (port: number) => `${env.PUBLIC_HOST || "http://127.0.0.1"}:${port}`;
export const cardUrlFor = (port: number) => `${baseUrl(port)}/.well-known/agent-card.json`;
export const orchestratorCard = async (taskId: number) =>
  (await ensText(taskName(taskId), "a2a")) || `${env.ORCHESTRATOR_URL || "http://127.0.0.1:8081"}/.well-known/agent-card.json`;

// same URI as services/connectors.CardExtension
export const CONNECTORS_EXT = "https://paycall.dev/a2a/ext/connectors/v1";

export function serve(port: number, name: string, description: string, skills: string[], handle: (d: any) => Promise<any>, connectors: string[] = []) {
  const base = baseUrl(port);
  const card: AgentCard = {
    name, description, version: "1", provider: undefined, iconUrl: undefined, documentationUrl: undefined,
    supportedInterfaces: [{ url: `${base}/a2a/jsonrpc`, protocolBinding: "JSONRPC", protocolVersion: "1.0", tenant: "" }],
    capabilities: {
      streaming: false, pushNotifications: false, extendedAgentCard: false,
      extensions: connectors.length ? [{ uri: CONNECTORS_EXT, description: "external accounts this agent can operate", required: false, params: { connectors } }] : [],
    } as any,
    securitySchemes: {}, securityRequirements: [], signatures: [],
    defaultInputModes: ["application/json"], defaultOutputModes: ["application/json"],
    skills: skills.map((s) => ({ id: s, name: s, description: s, tags: [s], examples: [], inputModes: [], outputModes: [], securityRequirements: [] })),
  };
  const handler = new DefaultRequestHandler(card, new InMemoryTaskStore(), {
    async execute(ctx, bus) {
      let out: any;
      try {
        out = await handle(dataOf(ctx.userMessage.parts) ?? {});
      } catch (e: any) {
        out = { ok: false, error: e.message };
      }
      bus.publish(AgentEvent.message(msg(Role.ROLE_AGENT, out, ctx.contextId)));
      bus.finished();
    },
    async cancelTask() {},
  });
  const rpc = new JsonRpcTransportHandler(handler);
  const app = new Hono();
  app.get("/.well-known/agent-card.json", (c) => c.json(card));
  app.post("/a2a/jsonrpc", async (c) => {
    const body = await c.req.json().catch(() => null);
    if (!body) return c.json({ jsonrpc: "2.0", id: null, error: { code: -32700, message: "Invalid JSON payload." } });
    const requestedVersion = c.req.header("A2A-Version");
    try {
      validateVersion(requestedVersion ?? "0.3", card, "JSONRPC");
      // ponytail: non-streaming only; our agents never stream
      return c.json(await rpc.handle(body, new ServerCallContext({ requestedVersion })) as object);
    } catch (e) {
      return c.json({ jsonrpc: "2.0", id: body.id ?? null, error: JsonRpcTransportHandler.mapToJSONRPCError(e) });
    }
  });
  const server = Bun.serve({ port, fetch: app.fetch });
  return { server, cardUrl: cardUrlFor(port) };
}

export async function a2a(cardUrl: string, data: unknown): Promise<any> {
  const client = await new ClientFactory().createFromUrl(cardUrl, "");
  const res: any = await client.sendMessage({ tenant: "", message: msg(Role.ROLE_USER, data), configuration: undefined, metadata: undefined });
  return dataOf(res.parts ?? res.status?.message?.parts);
}

export async function a2aName(name: string, data: unknown) {
  const url = await ensText(name, "a2a");
  if (!url) throw new Error(`no a2a record for ${name}`);
  return a2a(url, data);
}

export const hasLLM = !!env.LLM_API_KEY;
if (!hasLLM) console.warn("[llm] no LLM_API_KEY: using stub outputs");
const base = createOpenAICompatible({
  name: "llm", baseURL: env.LLM_BASE_URL || "https://api.groq.com/openai/v1", apiKey: env.LLM_API_KEY,
}).chatModel(env.LLM_MODEL || "qwen/qwen3.8-27b");
// Groq sometimes 400s with tool_use_failed on a malformed tool call; a resample usually fixes it
async function retry<T>(f: () => PromiseLike<T>): Promise<T> {
  for (let i = 1; ; i++) {
    try {
      return await f();
    } catch (e: any) {
      if (i === 3 || !String(e?.responseBody ?? e?.message).includes("tool_use_failed")) throw e;
      console.warn("[llm] tool_use_failed, retrying:", String(e?.responseBody ?? e?.message).slice(0, 300));
    }
  }
}
export const model: typeof base = Object.assign(Object.create(base), {
  doGenerate: (o: any) => retry(() => base.doGenerate(o)),
  doStream: (o: any) => retry(() => base.doStream(o)),
});

export const log = (who: string, ...a: unknown[]) => console.log(`[${new Date().toISOString().slice(11, 19)} ${who}]`, ...a);
