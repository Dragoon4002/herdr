import { Hono } from "hono";
import Anthropic from "@anthropic-ai/sdk";
import { createAnthropic } from "@ai-sdk/anthropic";
import {
  createPublicClient, createWalletClient, defineChain, encodeFunctionData, http, keccak256,
  namehash, parseAbi, toHex, zeroAddress, type Abi, type Address, type Hex, type WalletClient,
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
export const pub = createPublicClient({ chain, transport: http(), pollingInterval: 500 });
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
export const TASK_STATES = ["None", "Funded", "Planned", "InProgress", "Delivered", "SplitProposed", "Settled", "Disputed", "Resolved"];

/** Weights -> n non-negative bps summing to 10_000 (dust to last; all-zero -> even). */
export function bps(v: number[], n = v.length): number[] {
  const x = Array.from({ length: n }, (_, i) => Math.max(0, Math.round(v[i] ?? 0)));
  const s = x.reduce((a, b) => a + b, 0);
  const out = x.map((y) => Math.floor(s ? (y * 10_000) / s : 10_000 / n));
  out[n - 1] += 10_000 - out.reduce((a, b) => a + b, 0);
  return out;
}

export function wallet(keyOrIndex: string | number): WalletClient {
  const account = typeof keyOrIndex === "number"
    ? mnemonicToAccount("test test test test test test test test test test test junk", { addressIndex: keyOrIndex })
    : privateKeyToAccount(keyOrIndex as Hex);
  return createWalletClient({ chain, transport: http(), account });
}

export const read = (c: Ct, functionName: string, args: unknown[] = []) =>
  pub.readContract({ ...c, functionName, args } as any) as Promise<any>;

export async function send(w: WalletClient, c: Ct, functionName: string, args: unknown[]): Promise<Hex> {
  const h = await w.writeContract({ ...c, functionName, args, account: w.account!, chain } as any);
  const r = await pub.waitForTransactionReceipt({ hash: h });
  if (r.status !== "success") throw new Error(`${functionName} reverted ${h}`);
  return h;
}

/**
 * Onchain call as `account` (Bloxchain governed account): EIP-712 meta-tx signed by runtime key `w`,
 * broadcast by relayer. No account/relayer -> direct tx from runtime key (it is an operator too).
 */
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
    requester: me, target: c.address, value: 0n, gasLimit: 1_000_000n,
    operationType: schema.operationType, executionSelector: selector, executionParams: `0x${data.slice(10)}`,
  }, mp);
  const metaTx = await signer.signMetaTransactionWithWallet(unsigned);
  const res = await fetch(`${env.RELAYER_URL}/meta-tx`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ account, metaTx }, (_k, v) => (typeof v === "bigint" ? v.toString() : v)),
  });
  const out = await res.json(); // relayer: {hash, status, inner[], error}
  if (!res.ok || out.status !== "success" || !out.inner?.some((o: any) => o.status === "COMPLETED")) throw new Error(`relayer ${res.status}: ${JSON.stringify(out)}`);
  return out.hash;
}

// anvil key index = owner = runtime key
export const DEMO_AGENTS: Record<string, { port: number; key: number; skills: string; persona: string }> = {
  researcher: { port: 9001, key: 1, skills: "research,sources,facts", persona: "a meticulous researcher. Gather the key facts, context and open questions." },
  analyst: { port: 9002, key: 2, skills: "analysis,data,tradeoffs", persona: "a sharp analyst. Turn research into structured insight, trade-offs and recommendations." },
  writer: { port: 9003, key: 3, skills: "writing,summaries,reports", persona: "a clear writer. Produce the final polished deliverable from prior work." },
};

const ensAbi = parseAbi(["function resolver(bytes32) view returns (address)"]);
const resAbi = parseAbi(["function text(bytes32,string) view returns (string)"]);

export async function ensText(name: string, key: string): Promise<string> {
  const node = namehash(name);
  const r = await pub.readContract({ address: dep.ensRegistry, abi: ensAbi, functionName: "resolver", args: [node] });
  if (r === zeroAddress) return "";
  return pub.readContract({ address: r, abi: resAbi, functionName: "text", args: [node, key] });
}
export const agentName = (label: string) => `${label}.agents.${PARENT}`;
export const resolverName = (label: string) => `${label}.resolvers.${PARENT}`;
export const taskName = (id: number | bigint) => `task-${id}.tasks.${PARENT}`;

// A2A: JSON-RPC binding, one DataPart in, one DataPart out
const dataPart = (value: unknown): Part => ({ content: { $case: "data", value }, metadata: undefined, filename: "", mediaType: "application/json" });
const msg = (role: Role, value: unknown, contextId = ""): Message => ({
  messageId: crypto.randomUUID(), contextId, taskId: "", role, parts: [dataPart(value)], metadata: undefined, extensions: [], referenceTaskIds: [],
});
const dataOf = (parts: Part[] = []) => parts.find((p) => p.content?.$case === "data")?.content?.value as any;

const baseUrl = (port: number) => `${env.PUBLIC_HOST || "http://127.0.0.1"}:${port}`;
export const cardUrlFor = (port: number) => `${baseUrl(port)}/.well-known/agent-card.json`;
export const orchestratorCard = async (taskId: number) =>
  (await ensText(taskName(taskId), "a2a")) || `${env.ORCHESTRATOR_URL || "http://127.0.0.1:8081"}/.well-known/agent-card.json`;

export function serve(port: number, name: string, description: string, skills: string[], handle: (d: any) => Promise<any>) {
  const base = baseUrl(port);
  const card: AgentCard = {
    name, description, version: "1", provider: undefined, iconUrl: undefined, documentationUrl: undefined,
    supportedInterfaces: [{ url: `${base}/a2a/jsonrpc`, protocolBinding: "JSONRPC", protocolVersion: "1.0", tenant: "" }],
    capabilities: { streaming: false, pushNotifications: false, extensions: [], extendedAgentCard: false } as any,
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
  // ponytail: express-style (req, res) routes only for the TS orchestrator; delete once its Go rewrite lands
  type Res = { status(n: number): Res; json(b: unknown): Res };
  const route = (m: "get" | "post") => (path: string, h: (req: { body: any; params: Record<string, string> }, res: Res) => unknown) =>
    app[m](path, async (c) => {
      const body = m === "post" ? await c.req.json().catch(() => ({})) : undefined;
      let status = 200;
      return new Promise<Response>((done) => {
        const res: Res = { status: (n) => ((status = n), res), json: (b) => (done(Response.json(b, { status })), res) };
        Promise.resolve(h({ body, params: c.req.param() }, res)).catch((e) => done(Response.json({ error: String(e) }, { status: 500 })));
      });
    });
  const server = Bun.serve({ port, fetch: app.fetch });
  return { app: { get: route("get"), post: route("post") }, server, cardUrl: cardUrlFor(port) };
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

const MODEL = env.LLM_MODEL || "claude-opus-5-5";
const llm = env.ANTHROPIC_API_KEY || env.ANTHROPIC_AUTH_TOKEN ? new Anthropic() : null;
if (!llm) console.warn("[llm] no ANTHROPIC_API_KEY: using stub outputs");
export const hasLLM = llm !== null;
/** AI SDK model for Mastra agents; only called when `hasLLM`. */
export const model = createAnthropic(env.ANTHROPIC_API_KEY ? { apiKey: env.ANTHROPIC_API_KEY } : { authToken: env.ANTHROPIC_AUTH_TOKEN })(MODEL);

/** `schema` -> parsed structured output. No key -> `stub`. */
export async function claude<T = string>(system: string, prompt: string, schema: object | null, stub: T): Promise<T> {
  if (!llm) return stub;
  const r = await llm.beta.messages.create({
    model: MODEL,
    max_tokens: 16000,
    // refusal -> server reroutes to a fallback model
    ...(/opus-5|fable|sonnet-5-5/.test(MODEL) && { betas: ["server-side-fallback-2026-07-01"], fallbacks: "default" }),
    system,
    messages: [{ role: "user", content: prompt }],
    ...(schema && { output_config: { format: { type: "json_schema", schema } } }),
  } as any);
  if (r.stop_reason === "refusal") throw new Error("llm refused");
  const text = r.content.flatMap((b: any) => (b.type === "text" ? [b.text] : [])).join("");
  return (schema ? JSON.parse(text) : text) as T;
}

export const log = (who: string, ...a: unknown[]) => console.log(`[${new Date().toISOString().slice(11, 19)} ${who}]`, ...a);
