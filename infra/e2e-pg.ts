// Postgres + connectors e2e (after e2e.ts check): onboarding/tx helpers, connector filters + coverage,
// spec stored while the orchestrator is down, api + orchestrator restarts resume from Postgres.
import { C, ROOT, chain, hash, log, pub, send, wallet } from "../agents/lib.ts";

const env = process.env;
const API = env.API_URL || "http://127.0.0.1:8080";
const ORCH = env.ORCHESTRATOR_URL || "http://127.0.0.1:8081";
const PIDS = `${env.DATA}/pids`;
const creator = wallet(7);
const SLOW = chain.id === 31337 ? 1 : 5;
const results: [string, boolean, string][] = [];
const step = (name: string, ok: boolean, ev: string) => (results.push([name, ok, ev]), log(ok ? "PASS" : "FAIL", name, ev));
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const get = (p: string, base = API) => fetch(base + p).then((r) => r.json()) as Promise<any>;
const post = async (p: string, body: unknown) => {
  const r = await fetch(API + p, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  return { status: r.status, body: (await r.json()) as any };
};
async function until<T>(what: string, f: () => Promise<T | undefined | false>, secs = 120): Promise<T> {
  for (let i = 0; i < secs * 2 * SLOW; i++) { const v = await f().catch(() => undefined); if (v) return v; await sleep(500); }
  throw new Error(`timeout: ${what}`);
}

const pids = async () => (await Bun.file(PIDS).text()).trim().split("\n").map((l) => l.split(" ") as [string, string]);
async function stop(name: string) {
  const all = await pids();
  const pid = Number(all.find(([, n]) => n === name)![0]);
  process.kill(pid);
  await until(`${name} exit`, async () => { try { process.kill(pid, 0); return false; } catch { return true; } }, 15);
  await Bun.write(PIDS, all.filter(([, n]) => n !== name).map((l) => l.join(" ")).join("\n") + "\n");
}
async function start(name: string) {
  const p = Bun.spawn(["sh", "-c", `nohup bin/${name} >>"${env.DATA}/logs/${name}.log" 2>&1 & echo $!`], { cwd: ROOT, stdout: "pipe" });
  const pid = (await new Response(p.stdout).text()).trim();
  await Bun.write(PIDS, (await Bun.file(PIDS).text()) + `${pid} ${name}\n`);
}

const ids = Object.fromEntries((await get("/agents")).map((a: any) => [a.label, a.id]));
const card = (label: string) => `${env.PUBLIC_HOST || "http://127.0.0.1"}:${Number(env.PORT_OFFSET || 0) + { researcher: 9001, analyst: 9002, writer: 9003 }[label]!}/.well-known/agent-card.json`;

const cat = await get("/connectors");
const gh = await until("connectors indexed", async () => { const a = await get("/agents?connector=github&connector=notion"); return a.length && a; }, 30);
step("connector catalog + agent filter", cat.length >= 10 && gh.map((a: any) => a.label).join() === "writer",
  `${cat.length} connectors; ?connector=github&connector=notion -> ${gh.map((a: any) => `${a.label}[${a.connectors}]`)}`);

const okCard = await post("/onboarding/validate", { a2aUrl: card("writer"), name: "writer" });
const badCard = await post("/onboarding/validate", { a2aUrl: card("writer"), connectors: ["aws"] });
step("onboarding validate (card vs ENS connectors)", okCard.body.ok && okCard.body.connectorsMatch && !badCard.body.ok && badCard.body.connectorsMatch === false,
  `writer: ok=${okCard.body.ok} card=${okCard.body.connectors} skills=${okCard.body.skills}; declared aws -> ${badCard.body.problems}`);

const taken = await post("/tx/register-agent", { label: "writer", wallet: creator.account!.address, runtime: creator.account!.address, a2aUrl: card("writer"), skills: ["x"], connectors: [] });
const fresh = await post("/tx/register-agent", { label: "newbie", wallet: creator.account!.address, runtime: creator.account!.address, a2aUrl: card("writer"), skills: ["x"], connectors: ["slack"] });
const uncovered = await post("/tx/create-task", { description: "d", connectors: ["github"], agents: [ids.researcher], bounty: "1" });
step("tx helpers validate", taken.status === 409 && fresh.status === 200 && fresh.body.registerAgent.to === C.registry.address && fresh.body.next?.body.key === "connectors" && uncovered.status === 400,
  `taken ${taken.status}; newbie ${fresh.status} -> ${fresh.body.registerAgent?.data.slice(0, 10)}; researcher-only team for github -> ${uncovered.status} missing ${uncovered.body.missing}`);

// orchestrator down: API stores the spec, the restarted orchestrator plans it from Postgres
await stop("orchestrator");
const bounty = 500n * 10n ** 6n;
const ct = await post("/tx/create-task", { description: "Ship a dashboard of agent payments: query the payments DB, publish the report to the repo.", connectors: ["postgres", "github"], agents: [ids.analyst, ids.writer], bounty: bounty.toString() });
await send(creator, C.usdc, "mint", [creator.account!.address, bounty]);
for (const tx of [ct.body.approve, ct.body.createTask]) {
  const h = await creator.sendTransaction({ to: tx.to, data: tx.data, account: creator.account!, chain });
  await pub.waitForTransactionReceipt({ hash: h });
}
const id = Number(await pub.readContract({ ...C.escrow, functionName: "taskCount" } as any));
const run = await post(`/tasks/${id}/run`, { spec: ct.body.spec });
const t0 = await get(`/tasks/${id}`);
step("spec + connectors stored while orchestrator down", run.status === 502 && run.body.specStored && t0.spec === ct.body.spec && hash(t0.spec) === t0.specHash && t0.connectors.join() === "postgres,github",
  `task ${id} run -> ${run.status}; specHash ${t0.specHash}; connectors ${t0.connectors}`);

const before = await get("/health");
await stop("api");
await start("api");
const after = await until("api back", () => get("/health"), 30);
const resumed = (await Bun.file(`${env.DATA}/logs/api.log`).text()).match(/indexing from block (\d+)/g)!.at(-1)!;
const startBlock = Number(JSON.parse(await Bun.file(env.DEPLOYMENTS!).text()).startBlock);
step("api restart: no data loss, resumes from cursor", after.events >= before.events && Number(resumed.split(" ").at(-1)) > startBlock && (await get(`/tasks/${id}`)).spec === ct.body.spec,
  `events ${before.events} -> ${after.events}; ${resumed} (deploy block ${startBlock})`);

await start("orchestrator");
const t = await until(`task ${id} SplitProposed`, async () => { const x = await get(`/tasks/${id}`); return x.state === "SplitProposed" && x; }, 240);
const byAgent = Object.fromEntries(t.stages.map((s: any) => [s.agent.split(".")[0], s.connectors ?? []]));
step("orchestrator resumes from Postgres; connectors assigned to capable agents",
  byAgent.analyst.includes("postgres") && byAgent.writer.includes("github") && t.stages.every((s: any) => s.output && hash(s.output) === s.resultHash),
  `stages ${t.stages.map((s: any) => `${s.agent.split(".")[0]}[${s.connectors ?? ""}] score ${s.score}`).join(", ")}; outputs hash-match onchain`);

// proposeSplit lands onchain before the orchestrator records its tx; restart only once it has
const o1 = await until("orchestrator recorded split", async () => { const o = await get(`/tasks/${id}`, ORCH); return o.txs?.proposeSplit && o; }, 30);
await stop("orchestrator");
await start("orchestrator");
const o2 = await until("orchestrator back", () => get(`/tasks/${id}`, ORCH), 30);
step("orchestrator restart keeps plan + outputs", JSON.stringify(o1) === JSON.stringify(o2) && o2.status === "split_proposed",
  `status ${o2.status}, ${o2.stages.length} stages, planHash ${o2.planHash}`);

console.log("\n" + results.map(([n, ok]) => `${ok ? "PASS" : "FAIL"}  ${n}`).join("\n"));
process.exit(results.every((r) => r[1]) ? 0 : 1);
