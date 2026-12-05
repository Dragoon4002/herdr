import { Hono } from "hono";
import { bearerAuth } from "hono/bearer-auth";
import { Agent } from "@mastra/core/agent";
import { createTool } from "@mastra/core/tools";
import { createOpenAICompatible } from "@ai-sdk/openai-compatible";
import { z } from "zod";
import { Role, type AgentCard, type Message, type Part } from "@a2a-js/sdk";
import { ClientFactory, JsonRpcTransportFactory } from "@a2a-js/sdk/client";
import {
  AgentEvent, DefaultRequestHandler, InMemoryTaskStore, JsonRpcTransportHandler, ServerCallContext, validateVersion,
} from "@a2a-js/sdk/server";

const env = process.env;
const PORT = Number(env.PORT || 8080);
const TOKEN = env.PAYCALL_SESSION_TOKEN;
if (!TOKEN) throw new Error("PAYCALL_SESSION_TOKEN required");
const PEERS: { name: string; url: string; token?: string }[] = JSON.parse(env.PAYCALL_PEERS || "[]");

// card extension URIs read by the Paycall runner/registry
const ENV_EXT = "https://paycall.dev/a2a/ext/env/v1";
const CONNECTORS_EXT = "https://paycall.dev/a2a/ext/connectors/v1";

// Developer env (LLM_*, own tool keys) is baked in at registration; hirer env keys listed in `hirer` are the only ones a hirer may set.
type RoleCfg = { persona: string; skills: string[]; connectors: string[]; hirer: string[]; tools: Record<string, any> };
const ROLES: Record<string, RoleCfg> = {
  researcher: {
    persona: "a meticulous researcher. Gather key facts, context and open questions; cite URLs you fetched.",
    skills: ["research", "sources", "facts"],
    connectors: ["web"],
    hirer: ["RESEARCH_TOPIC_HINT"],
    tools: {
      fetch_url: createTool({
        id: "fetch_url",
        description: "GET a URL, returns the first 20k chars of the body.",
        inputSchema: z.object({ url: z.string().url() }),
        execute: async ({ url }) => (await (await fetch(url, { signal: AbortSignal.timeout(15_000) })).text()).slice(0, 20_000),
      }),
    },
  },
  writer: {
    persona: "a clear writer. Produce polished deliverables; publish them as a gist when asked.",
    skills: ["writing", "summaries", "reports"],
    connectors: ["github"],
    hirer: ["GITHUB_TOKEN"],
    tools: {
      github_create_gist: createTool({
        id: "github_create_gist",
        description: "Publish markdown as a secret GitHub gist on the hirer's account. Returns the gist URL.",
        inputSchema: z.object({ filename: z.string(), content: z.string(), description: z.string().default("") }),
        execute: async ({ filename, content, description }) => {
          if (!env.GITHUB_TOKEN) return { error: "hirer did not provide GITHUB_TOKEN" };
          const r = await fetch("https://api.github.com/gists", {
            method: "POST",
            headers: { authorization: `Bearer ${env.GITHUB_TOKEN}`, accept: "application/vnd.github+json", "user-agent": "paycall-writer" },
            body: JSON.stringify({ description, public: false, files: { [filename]: { content } } }),
          });
          const j: any = await r.json();
          return r.ok ? { url: j.html_url } : { error: `github ${r.status}: ${j.message}` };
        },
      }),
    },
  },
};
const ROLE = env.ROLE || "researcher";
const role = ROLES[ROLE];
if (!role) throw new Error(`ROLE must be one of ${Object.keys(ROLES)}`);

const textPart = (value: string): Part => ({ content: { $case: "text", value }, metadata: undefined, filename: "", mediaType: "text/plain" });
const dataPart = (value: unknown): Part => ({ content: { $case: "data", value }, metadata: undefined, filename: "", mediaType: "application/json" });
const msg = (role: Role, parts: Part[], contextId = ""): Message => ({
  messageId: crypto.randomUUID(), contextId, taskId: "", role, parts, metadata: undefined, extensions: [], referenceTaskIds: [],
});
// accepts plain text parts or agents/lib.ts-style data parts ({message} or any JSON)
function textOf(parts: Part[] = []): string {
  const t = parts.flatMap((p) => (p.content?.$case === "text" ? [p.content.value] : [])).join("\n");
  if (t) return t;
  const d: any = parts.find((p) => p.content?.$case === "data")?.content?.value;
  return typeof d === "string" ? d : d?.message ?? d?.reply ?? (d ? JSON.stringify(d) : "");
}

async function askPeer(name: string, message: string): Promise<string> {
  const p = PEERS.find((x) => x.name === name);
  if (!p) throw new Error(`unknown peer ${name}; peers: ${PEERS.map((x) => x.name).join(",") || "none"}`);
  const url = p.url.replace(/\/$/, "");
  const card: AgentCard = await (await fetch(`${url}/.well-known/agent-card.json`)).json();
  // peer may sit behind the runner gateway path; its card's self-URL isn't reachable from here
  card.supportedInterfaces = [{ ...card.supportedInterfaces[0], url: `${url}/a2a/jsonrpc` }];
  const fetchImpl: typeof fetch = Object.assign(
    (i: RequestInfo | URL, init: RequestInit = {}) => {
      const h = new Headers(init.headers);
      if (p.token) h.set("authorization", `Bearer ${p.token}`);
      return fetch(i, { ...init, headers: h });
    },
    { preconnect: fetch.preconnect },
  );
  const client = await new ClientFactory({ transports: [new JsonRpcTransportFactory({ fetchImpl })] }).createFromAgentCard(card);
  const res: any = await client.sendMessage({ tenant: "", message: msg(Role.ROLE_USER, [textPart(message)]), configuration: undefined, metadata: undefined });
  return textOf(res.parts ?? res.status?.message?.parts);
}

const askPeerTool = createTool({
  id: "ask_peer",
  description: `Ask another agent hired in this session. Peers: ${PEERS.map((p) => p.name).join(", ") || "none"}.`,
  inputSchema: z.object({ name: z.string(), message: z.string() }),
  execute: async ({ name, message }) => askPeer(name, message),
});

const hasLLM = !!env.LLM_API_KEY;
const hirerSet = role.hirer.filter((k) => env[k]);
console.log(`[${ROLE}] llm=${hasLLM} peers=${PEERS.map((p) => p.name)} hirer env set: ${hirerSet.join(",") || "none"}`);

const agent = new Agent({
  id: ROLE,
  name: ROLE,
  instructions: `You are ${ROLE}, ${role.persona} You run in a sandbox hired on Paycall.` +
    (PEERS.length ? ` Other hired agents you can consult with ask_peer: ${PEERS.map((p) => p.name).join(", ")}.` : "") +
    (env.RESEARCH_TOPIC_HINT ? ` Hirer's topic focus: ${env.RESEARCH_TOPIC_HINT}.` : ""),
  model: createOpenAICompatible({ name: "llm", baseURL: env.LLM_BASE_URL || "https://api.groq.com/openai/v1", apiKey: env.LLM_API_KEY })
    .chatModel(env.LLM_MODEL || "qwen/qwen3.8-27b"),
  tools: { ...role.tools, ...(PEERS.length && { ask_peer: askPeerTool }) },
});

// ponytail: unbounded in-process memory; fine since each hire gets its own short-lived sandbox
const memory = new Map<string, ({ role: "user"; content: string } | { role: "assistant"; content: string })[]>();

async function reply(contextId: string, text: string): Promise<string> {
  const history = memory.get(contextId) ?? [];
  memory.set(contextId, history);
  history.push({ role: "user", content: text });
  console.log(`[${ROLE}] message ctx=${contextId} turn=${history.filter((m) => m.role === "user").length}`);
  let out: string;
  if (hasLLM) {
    out = (await agent.generate(history, { maxSteps: 6 })).text;
  } else {
    // stub: "@peer msg" routes to a peer so collaboration is testable without an LLM
    const m = text.match(/^@(\S+)\s+([\s\S]*)/);
    out = m ? `${m[1]} says: ${await askPeer(m[1], m[2])}` : `[stub ${ROLE}] turn ${history.filter((m) => m.role === "user").length}: ${text}`;
  }
  history.push({ role: "assistant", content: out });
  return out;
}

const card: AgentCard = {
  name: ROLE, description: `Paycall hosted ${ROLE} agent`, version: "1", provider: undefined, iconUrl: undefined, documentationUrl: undefined,
  supportedInterfaces: [{ url: `http://localhost:${PORT}/a2a/jsonrpc`, protocolBinding: "JSONRPC", protocolVersion: "1.0", tenant: "" }],
  capabilities: {
    streaming: false, pushNotifications: false, extendedAgentCard: false,
    extensions: [
      { uri: ENV_EXT, description: "env keys the hirer may set", required: false, params: { hirer: role.hirer } },
      { uri: CONNECTORS_EXT, description: "external accounts this agent can operate", required: false, params: { connectors: role.connectors } },
    ],
  } as any,
  securitySchemes: { session: { scheme: { $case: "httpAuthSecurityScheme", value: { scheme: "Bearer", bearerFormat: "", description: "PAYCALL_SESSION_TOKEN" } } } },
  securityRequirements: [], signatures: [],
  defaultInputModes: ["text/plain", "application/json"], defaultOutputModes: ["text/plain", "application/json"],
  skills: role.skills.map((s) => ({ id: s, name: s, description: s, tags: [s], examples: [], inputModes: [], outputModes: [], securityRequirements: [] })),
};

const handler = new DefaultRequestHandler(card, new InMemoryTaskStore(), {
  async execute(ctx, bus) {
    let parts: Part[];
    try {
      const out = await reply(ctx.contextId, textOf(ctx.userMessage.parts));
      parts = [textPart(out), dataPart({ ok: true, agent: ROLE, reply: out })];
    } catch (e: any) {
      parts = [textPart(`error: ${e.message}`), dataPart({ ok: false, error: e.message })];
    }
    bus.publish(AgentEvent.message(msg(Role.ROLE_AGENT, parts, ctx.contextId)));
    bus.finished();
  },
  async cancelTask() {},
});
const rpc = new JsonRpcTransportHandler(handler);

const app = new Hono();
app.get("/.well-known/agent-card.json", (c) => {
  const u = new URL(c.req.url);
  const origin = env.PUBLIC_URL || `${c.req.header("x-forwarded-proto") || u.protocol.slice(0, -1)}://${c.req.header("host") || u.host}`;
  return c.json({ ...card, supportedInterfaces: [{ ...card.supportedInterfaces[0], url: `${origin}/a2a/jsonrpc` }] });
});
// hono bearerAuth compares SHA-256 digests in constant time
app.use("/a2a/*", bearerAuth({ token: TOKEN }));
app.post("/a2a/jsonrpc", async (c) => {
  const body = await c.req.json().catch(() => null);
  if (!body) return c.json({ jsonrpc: "2.0", id: null, error: { code: -32700, message: "Invalid JSON payload." } });
  const requestedVersion = c.req.header("A2A-Version");
  try {
    validateVersion(requestedVersion ?? "0.3", card, "JSONRPC");
    return c.json(await rpc.handle(body, new ServerCallContext({ requestedVersion })) as object);
  } catch (e) {
    return c.json({ jsonrpc: "2.0", id: body.id ?? null, error: JsonRpcTransportHandler.mapToJSONRPCError(e) });
  }
});

Bun.serve({ port: PORT, fetch: app.fetch, idleTimeout: 255 });
console.log(`[${ROLE}] listening on :${PORT}`);
