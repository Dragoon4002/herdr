// API :8080. Reads: chain (indexed events) + orchestrator state + stored spec text. SSE of indexed events.
// GET /agents /agents/:name /resolvers /tasks /tasks/:id /events  POST /tasks/:id/run {spec?}
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import { C, ROOT, dep, ensText, hash, log, pub, read } from "../../agents/lib.ts";

const env = process.env;
const PORT = Number(env.API_PORT ?? 8080);
const ORCH = env.ORCHESTRATOR_URL ?? "http://127.0.0.1:8081";
const DB = env.DB_PATH ?? `${ROOT}.data/api.json`;
const ACCOUNTS = env.ACCOUNTS_FILE ?? `${ROOT}contracts/deployments/anvil.accounts.json`;
const STATES = ["None", "Funded", "Planned", "InProgress", "Delivered", "SplitProposed", "Settled", "Disputed", "Resolved"];

// ponytail: JSON file db (spec text only); sqlite if more than specs
const db: { specs: Record<string, string> } = existsSync(DB) ? JSON.parse(readFileSync(DB, "utf8")) : { specs: {} };
const save = () => (mkdirSync(dirname(DB), { recursive: true }), writeFileSync(DB, JSON.stringify(db)));

// ---------------- indexer: all escrow/staking/registry events, in memory ----------------
type Ev = { type: string; contract: string; block: number; tx: string; taskId?: number; args: Record<string, unknown> };
const events: Ev[] = [];
const subs = new Set<(e: Ev) => void>();
const plain = (v: unknown): unknown => (typeof v === "bigint" ? v.toString() : Array.isArray(v) ? v.map(plain) : v);
let from = BigInt(dep.startBlock ?? 0);
async function index() {
  const to = await pub.getBlockNumber();
  if (to < from) return;
  for (const [name, c] of Object.entries({ escrow: C.escrow, staking: C.staking, registry: C.registry })) {
    const logs: any[] = await pub.getContractEvents({ ...c, fromBlock: from, toBlock: to } as any);
    for (const l of logs) {
      const args = Object.fromEntries(Object.entries(l.args ?? {}).map(([k, v]) => [k, plain(v)]));
      const id = args.taskId ?? (name === "escrow" ? args.id : undefined);
      const e: Ev = { type: l.eventName, contract: name, block: Number(l.blockNumber), tx: l.transactionHash, args, ...(id !== undefined && { taskId: Number(id) }) };
      events.push(e);
      subs.forEach((f) => f(e));
    }
  }
  events.sort((a, b) => a.block - b.block);
  from = to + 1n;
}
const loop = () => index().catch((e) => log("api", "index", e.shortMessage ?? e.message)).finally(() => setTimeout(loop, 1000));
loop();

// ---------------- reads ----------------
const accounts = () => (existsSync(ACCOUNTS) ? Object.entries(JSON.parse(readFileSync(ACCOUNTS, "utf8")).accounts) : []) as [string, any][];
const bloxOf = (addr: string) => accounts().find(([, a]) => a.address.toLowerCase() === addr.toLowerCase())?.[1] ?? null;
const RECORDS = ["a2a", "skills", "role", "status", "version", "reputation", "token", "pool"];

async function agentById(id: number) {
  const a = await read(C.registry, "agent", [BigInt(id)]);
  const name = `${a.label}.agents.${dep.ensParent ?? "paycall.eth"}`;
  const records = Object.fromEntries(await Promise.all(RECORDS.map(async (k) => [k, await ensText(name, k)])));
  const [usdc, pending] = await Promise.all([read(C.usdc, "balanceOf", [a.wallet]), read(C.escrow, "pending", [BigInt(id)])]);
  return {
    id, name, label: a.label, owner: a.owner, wallet: a.wallet, runtime: a.runtime, token: a.token, poolId: a.poolId,
    reputation: Number(a.reputation), usdc: usdc.toString(), pendingTasks: Number(pending), records, bloxchain: bloxOf(a.wallet),
  };
}
async function agents() {
  const n = Number(await read(C.registry, "agentCount"));
  return Promise.all(Array.from({ length: n }, (_, i) => agentById(i + 1)));
}
async function resolvers() {
  return Promise.all(events.filter((e) => e.type === "ResolverRegistered").map(async (e) => {
    const w = e.args.wallet as string;
    return {
      name: `${e.args.label}.resolvers.${dep.ensParent ?? "paycall.eth"}`, wallet: w,
      stake: (await read(C.staking, "stakeOf", [w])).toString(), busy: Number(await read(C.staking, "busy", [w])),
      slashed: events.filter((x) => x.type === "Slashed" && x.args.resolver === w).map((x) => ({ taskId: x.taskId, amount: x.args.amount, tx: x.tx })),
      bloxchain: bloxOf(w),
    };
  }));
}

async function task(id: number) {
  const t = await read(C.escrow, "getTask", [BigInt(id)]);
  const orch = await fetch(`${ORCH}/tasks/${id}`).then((r) => (r.ok ? r.json() : null)).catch(() => null);
  const evs = events.filter((e) => e.taskId === id);
  const d = await read(C.staking, "getDispute", [BigInt(id)]);
  const dispute = d.resolvers.length ? {
    deadline: Number(d.deadline), done: d.done,
    resolvers: await Promise.all(d.resolvers.map(async (r: string) => ({ resolver: r, ruling: (await read(C.staking, "rulingOf", [BigInt(id), r])).map(Number) }))),
  } : null;
  return {
    id, state: STATES[t.state], creator: t.creator, bounty: t.bounty.toString(), specHash: t.spec, planHash: t.plan, deadline: Number(t.deadline),
    spec: db.specs[id] ?? orch?.spec ?? null,
    agents: t.agents.map(Number),
    stages: t.agents.map((aid: bigint, i: number) => {
      const s = orch?.stages?.[i];
      return { index: i, agentId: Number(aid), agent: s?.agent, title: s?.title, instructions: s?.instructions, output: s?.result, score: s?.score ?? t.scores[i], rationale: s?.rationale,
        resultHash: t.results[i], status: t.results[i] !== `0x${"0".repeat(64)}` ? "submitted" : "pending" };
    }),
    scores: t.scores.map(Number), proposedSplit: orch?.split ?? null, split: t.split.map(Number),
    approvals: evs.filter((e) => e.type === "Approved").map((e) => ({ by: e.args.by, tx: e.tx })),
    dispute,
    settlement: evs.filter((e) => ["Payout", "Settled", "DisputeResolved", "Slashed", "Rewarded"].includes(e.type)).map((e) => ({ type: e.type, tx: e.tx, args: e.args })),
    orchestratorTxs: orch?.txs ?? {},
    events: evs,
  };
}

// ---------------- http ----------------
const json = (b: unknown, status = 200) => Response.json(b, { status, headers: { "access-control-allow-origin": "*" } });
Bun.serve({
  port: PORT,
  idleTimeout: 0, // SSE
  async fetch(req) {
    const u = new URL(req.url);
    const p = u.pathname.split("/").filter(Boolean);
    try {
      if (req.method === "GET") {
        if (u.pathname === "/health") return json({ ok: true, events: events.length });
        if (u.pathname === "/agents") return json(await agents());
        if (p[0] === "agents" && p[1]) {
          const label = p[1].split(".")[0];
          const all = await agents();
          const a = all.find((x) => x.label === label || x.id === Number(p[1]));
          return a ? json(a) : json({ error: "not found" }, 404);
        }
        if (u.pathname === "/resolvers") return json(await resolvers());
        if (u.pathname === "/tasks") {
          const n = Number(await read(C.escrow, "taskCount"));
          return json(await Promise.all(Array.from({ length: n }, (_, i) => task(i + 1))));
        }
        if (p[0] === "tasks" && p[1] && !p[2]) {
          const id = Number(p[1]);
          if (!(id >= 1 && id <= Number(await read(C.escrow, "taskCount")))) return json({ error: "not found" }, 404);
          return json(await task(id));
        }
        if (u.pathname === "/events") {
          let f: (e: Ev) => void;
          const stream = new ReadableStream({
            start(c) {
              const enc = new TextEncoder();
              f = (e) => c.enqueue(enc.encode(`data: ${JSON.stringify(e)}\n\n`));
              if (u.searchParams.has("replay")) events.forEach(f);
              subs.add(f);
            },
            cancel() { subs.delete(f); },
          });
          return new Response(stream, { headers: { "content-type": "text/event-stream", "cache-control": "no-cache", "access-control-allow-origin": "*" } });
        }
      }
      if (req.method === "POST" && p[0] === "tasks" && p[2] === "run") {
        const id = Number(p[1]);
        const body = await req.json().catch(() => ({}));
        if (body.spec) {
          const t = await read(C.escrow, "getTask", [BigInt(id)]);
          if (hash(body.spec) !== t.spec) return json({ error: "spec does not match onchain hash" }, 400);
          db.specs[id] = body.spec;
          save();
        }
        const r = await fetch(`${ORCH}/run`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ taskId: id, spec: db.specs[id] }) });
        return json(await r.json(), r.status);
      }
      return json({ error: "not found" }, 404);
    } catch (e: any) {
      return json({ error: e.shortMessage ?? e.message }, 500);
    }
  },
});
log("api", `:${PORT} orchestrator ${ORCH}`);
