// Runs researcher + writer images on one docker network as peers and checks card, bearer, message/send, memory, ask_peer.
// Stub LLM: `bun smoke.ts`. Real LLM: `bun --env-file=../../.env smoke.ts` (LLM_* forwarded by name, values never on argv).
import { Role, type Part } from "@a2a-js/sdk";
import { ClientFactory, JsonRpcTransportFactory } from "@a2a-js/sdk/client";

const $ = async (...cmd: string[]) => {
  const p = Bun.spawn(cmd, { stdout: "pipe", stderr: "pipe" });
  const [out, err, code] = [await new Response(p.stdout).text(), await new Response(p.stderr).text(), await p.exited];
  if (code) throw new Error(`${cmd.slice(0, 3).join(" ")}: ${err}`);
  return out.trim();
};
const ok = (cond: unknown, what: string) => {
  if (!cond) throw new Error(`FAIL ${what}`);
  console.log(`ok  ${what}`);
};
const llm = !!process.env.LLM_API_KEY;
const id = crypto.randomUUID().slice(0, 8);
const net = `paycall-smoke-${id}`;
const agents = {
  researcher: { image: "paycall/researcher:dev", token: crypto.randomUUID(), url: "" },
  writer: { image: "paycall/writer:dev", token: crypto.randomUUID(), url: "" },
};
const cname = (n: string) => `${n}-${id}`;

async function send(name: keyof typeof agents, text: string, contextId = "") {
  const a = agents[name];
  const fetchImpl: typeof fetch = Object.assign(
    (i: RequestInfo | URL, init: RequestInit = {}) => fetch(i, { ...init, headers: { ...Object.fromEntries(new Headers(init.headers)), authorization: `Bearer ${a.token}` } }),
    { preconnect: fetch.preconnect },
  );
  const client = await new ClientFactory({ transports: [new JsonRpcTransportFactory({ fetchImpl })] }).createFromUrl(a.url);
  const res: any = await client.sendMessage({
    tenant: "", configuration: undefined, metadata: undefined,
    message: { messageId: crypto.randomUUID(), contextId, taskId: "", role: Role.ROLE_USER, metadata: undefined, extensions: [], referenceTaskIds: [],
      parts: [{ content: { $case: "text", value: text }, metadata: undefined, filename: "", mediaType: "text/plain" }] },
  });
  const parts: Part[] = res.parts ?? res.status?.message?.parts;
  return { contextId: res.contextId as string, data: parts.find((p) => p.content?.$case === "data")?.content?.value as any };
}

try {
  await $("docker", "network", "create", net);
  for (const [name, a] of Object.entries(agents)) {
    const peer = name === "researcher" ? "writer" : "researcher";
    const peers = JSON.stringify([{ name: peer, url: `http://${cname(peer)}:8080`, token: agents[peer as keyof typeof agents].token }]);
    await $("docker", "run", "-d", "--rm", "--name", cname(name), "--network", net, "-p", "127.0.0.1::8080",
      "-e", `PAYCALL_SESSION_TOKEN=${a.token}`, "-e", `PAYCALL_PEERS=${peers}`,
      "-e", "LLM_BASE_URL", "-e", "LLM_API_KEY", "-e", "LLM_MODEL", a.image);
    a.url = `http://${await $("docker", "port", cname(name), "8080/tcp")}`.split("\n")[0];
  }
  for (const a of Object.values(agents)) {
    for (let i = 0; i < 50 && !(await fetch(`${a.url}/.well-known/agent-card.json`).then((r) => r.ok, () => false)); i++) await Bun.sleep(200);
  }

  const card: any = await (await fetch(`${agents.writer.url}/.well-known/agent-card.json`)).json();
  const ext = (uri: string) => card.capabilities.extensions.find((e: any) => e.uri === uri)?.params;
  ok(ext("https://paycall.dev/a2a/ext/env/v1")?.hirer?.includes("GITHUB_TOKEN"), "card env ext {hirer:[GITHUB_TOKEN]}");
  ok(ext("https://paycall.dev/a2a/ext/connectors/v1")?.connectors?.includes("github"), "card connectors ext");

  const rpc = (auth?: string) => fetch(`${agents.writer.url}/a2a/jsonrpc`, {
    method: "POST", headers: { "content-type": "application/json", ...(auth && { authorization: auth }) },
    body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "message/send", params: {} }),
  }).then((r) => r.status);
  ok((await rpc()) === 401, "401 without bearer");
  ok((await rpc(`Bearer ${agents.researcher.token}`)) === 401, "401 with another session's bearer");

  const first = await send("writer", llm ? "Remember the codeword: PINEAPPLE. Reply with just OK." : "hello");
  ok(first.data?.ok && first.data.reply, `message/send -> ${JSON.stringify(first.data.reply).slice(0, 80)}`);
  const second = await send("writer", llm ? "What was the codeword? Reply with just the word." : "again", first.contextId);
  ok(llm ? /pineapple/i.test(second.data.reply) : second.data.reply.includes("turn 2"), `memory per contextId -> ${JSON.stringify(second.data.reply).slice(0, 80)}`);

  const before = (await $("docker", "logs", cname("writer"))).split("\n").filter((l) => l.includes("message ctx=")).length;
  const peer = await send("researcher", llm
    ? "Use the ask_peer tool to ask the writer for a one-line tagline for a marketplace of hireable AI agents. Reply with the writer's tagline."
    : "@writer tagline please");
  const after = (await $("docker", "logs", cname("writer"))).split("\n").filter((l) => l.includes("message ctx=")).length;
  ok(peer.data?.ok && after > before, `researcher -> writer via ask_peer -> ${JSON.stringify(peer.data.reply).slice(0, 100)}`);
  console.log(`smoke passed (${llm ? "real LLM" : "stub LLM"})`);
} finally {
  for (const n of Object.keys(agents)) await $("docker", "rm", "-f", cname(n)).catch(() => {});
  await $("docker", "network", "rm", net).catch(() => {});
}
