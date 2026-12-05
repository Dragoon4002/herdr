import { C, ROOT, chain, hash, log, pub, read, send, wallet } from "../agents/lib.ts";

const env = process.env;
const API = env.API_URL || "http://127.0.0.1:8080";
const anvil = chain.id === 31337;
const SLOW = anvil ? 1 : 5; // 12s blocks + real LLM
const creator = wallet(7);
const owners = [wallet(1), wallet(2), wallet(3)]; // seed: agent owner = wallet (EOA path)
const get = (p: string) => fetch(API + p).then((r) => r.json()) as Promise<any>;
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const results: [string, boolean, string][] = [];
const step = (name: string, ok: boolean, ev: string) => (results.push([name, ok, ev]), log(ok ? "PASS" : "FAIL", name, ev));
async function until<T>(what: string, f: () => Promise<T | undefined | false>, secs = 120): Promise<T> {
  for (let i = 0; i < secs * 2 * SLOW; i++) { const v = await f().catch(() => undefined); if (v) return v; await sleep(500); }
  throw new Error(`timeout: ${what}`);
}

async function createTask(n: number, spec: string) {
  const agents = (await get("/agents")).filter((a: any) => ["researcher", "analyst", "writer"].includes(a.label)).slice(0, n).map((a: any) => BigInt(a.id));
  if (agents.length < n) throw new Error("demo agents missing: run make seed");
  const bounty = 1000n * 10n ** 6n;
  await send(creator, C.usdc, "mint", [creator.account!.address, bounty]);
  await send(creator, C.usdc, "approve", [C.escrow.address, bounty]);
  const tx = await send(creator, C.escrow, "createTask", [bounty, hash(spec), agents]);
  const id = Number(await read(C.escrow, "taskCount"));
  const r = await fetch(`${API}/tasks/${id}/run`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ spec }) });
  if (!r.ok) throw new Error(`run: ${await r.text()}`);
  log("task", `#${id} created ${tx}, running`);
  return id;
}
const waitState = (id: number, s: string, secs = 180) => until(`task ${id} ${s}`, async () => { const t = await get(`/tasks/${id}`); return t.state === s && t; }, secs);

async function check() {
  for (const [n, u] of [["api", `${API}/health`], ["relayer", `${env.RELAYER_URL || "http://127.0.0.1:8082"}/health`], ["orchestrator", `${env.ORCHESTRATOR_URL || "http://127.0.0.1:8081"}/.well-known/agent-card.json`]])
    step(`${n} up`, (await fetch(u).catch(() => null))?.ok ?? false, u);
  const agents = await get("/agents");
  step("agents registered (ENS)", agents.length >= 3, agents.map((a: any) => `${a.name} a2a=${a.records.a2a}`).join("; "));

  const t1 = await createTask(3, "Write a short market brief on agent-to-agent payment protocols in 2026.");
  let t = await waitState(t1, "SplitProposed");
  step("plan + stages + split proposed", t.stages.every((s: any) => s.status === "submitted"),
    `plan ${t.planHash}; stages ${t.stages.map((s: any) => `${s.agent}:${s.score}`).join(", ")}; split ${t.split}`);
  for (const w of [creator, ...owners.slice(0, t.agents.length)]) await send(w, C.escrow, "approve", [BigInt(t1)]);
  await waitState(t1, "Settled", 30);
  t = await until("payout indexed", async () => { const x = await get(`/tasks/${t1}`); return x.settlement.some((e: any) => e.type === "Payout") && x; }, 15);
  const pays = t.settlement.filter((e: any) => e.type === "Payout");
  step("approvals -> settled w/ buyback", pays.length === t.agents.length && pays.every((p: any) => BigInt(p.args.buybackUsdc) > 0n),
    `approvals ${t.approvals.length}, settle tx ${pays[0]?.tx}, payouts ${pays.map((p: any) => `${p.args.usdc}+buyback ${p.args.buybackUsdc}`).join(", ")}`);

  const t2 = await createTask(2, "Compare three approaches to onchain dispute resolution for AI agents.");
  await waitState(t2, "SplitProposed");
  const dtx = await send(creator, C.escrow, "dispute", [BigInt(t2)]);
  step("creator rejects -> dispute opened", (await get(`/tasks/${t2}`)).state === "Disputed", `dispute tx ${dtx}`);
  const d = await until("2 rulings", async () => { const x = (await get(`/tasks/${t2}`)).dispute; return x?.resolvers.filter((r: any) => r.ruling.length).length >= 2 && x; }, 120);
  step("online resolvers rule", true, d.resolvers.map((r: any) => `${r.resolver}: ${r.ruling.join("/") || "none"}`).join("; "));
  const offline = wallet(6).account!.address; // resolver-3, OFFLINE=1
  const before: bigint = await read(C.staking, "stakeOf", [offline]);
  const deadline = BigInt((await read(C.staking, "getDispute", [BigInt(t2)])).deadline);
  if (anvil) {
    await pub.request({ method: "evm_increaseTime" as any, params: [86_401] as any });
    await pub.request({ method: "evm_mine" as any, params: [] as any });
  } else {
    log("wait", `ruling window: until ${new Date(Number(deadline) * 1000).toISOString()}`);
    await until("ruling deadline", async () => (await pub.getBlock()).timestamp > deadline, Number(deadline) + 120 - Date.now() / 1000);
  }
  await waitState(t2, "Resolved", 30); // keeper calls staking.resolve
  t = await until("slash indexed", async () => { const x = await get(`/tasks/${t2}`); return x.settlement.some((e: any) => e.type === "Slashed") && x; }, 15);
  const slash = t.settlement.find((e: any) => e.type === "Slashed");
  step("offline resolver slashed + task resolved", slash?.args.resolver === offline && (await read(C.staking, "stakeOf", [offline])) === before / 2n,
    `slash tx ${slash?.tx} resolver ${slash?.args.resolver} amount ${slash?.args.amount}; split ${t.split}`);

  const p = Bun.spawnSync(["bun", `${ROOT}services/relayer/src/demo.ts`], { stdout: "pipe", stderr: "pipe" });
  const out = p.stdout.toString() + p.stderr.toString();
  step("bloxchain allowed + rejected", p.exitCode === 0, out.split("\n").filter((l) => /ALLOWED|REJECTED|error/i.test(l)).join(" | "));

  console.log("\n" + results.map(([n, ok]) => `${ok ? "PASS" : "FAIL"}  ${n}`).join("\n"));
  process.exit(results.every((r) => r[1]) ? 0 : 1);
}

const [cmd, n] = process.argv.slice(2);
if (cmd === "task") console.log(await createTask(Number(n ?? 3), "Research, analyse and write a one-page brief on Uniswap v4 hooks for agent tokens."));
else if (cmd === "check") await check();
else console.log("usage: bun infra/e2e.ts task [n] | check");
