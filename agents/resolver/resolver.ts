// Resolver agent. INDEX=1|2|3 bun agents/resolver/resolver.ts  (OFFLINE=1 -> never rules, gets slashed)
// Polls DisputeOpened, fetches evidence from task orchestrator over A2A (ENS task a2a), Claude judges, submitRuling via relayer.
import { C, a2a, claude, dep, ensText, log, pub, read, relay, resolverName, serve, taskName, wallet } from "../lib.ts";

const env = process.env;
const INDEX = Number(env.INDEX || 1);
const LABEL = `resolver-${INDEX}`;
const NAME = resolverName(LABEL);
const OFFLINE = env.OFFLINE === "1";
const me = wallet(env.RESOLVER_KEY || 3 + INDEX); // anvil 4..6
const account = env.RESOLVER_ACCOUNT || undefined; // Bloxchain account (= staker) if set
const staker = (account ?? me.account!.address).toLowerCase();

/** Normalize to n non-negative ints summing to 10_000 (dust to last). */
function normalize(v: number[], n: number): number[] {
  const x = Array.from({ length: n }, (_, i) => Math.max(0, Math.round(v[i] ?? 0)));
  const s = x.reduce((a, b) => a + b, 0);
  const bps = x.map((y) => Math.floor(s ? (y * 10_000) / s : 10_000 / n));
  bps[n - 1] += 10_000 - bps.reduce((a, b) => a + b, 0);
  return bps;
}

async function rule(taskId: number, nAgents: number) {
  if ((await read(C.staking, "rulingOf", [BigInt(taskId), staker])).length) return;
  const url = (await ensText(taskName(taskId), "a2a")) || `${env.ORCHESTRATOR_URL || "http://127.0.0.1:8081"}/.well-known/agent-card.json`;
  const ev = await a2a(url, { type: "get_evidence", taskId });
  if (ev?.error) throw new Error(ev.error);
  const r = await claude(
    "You are an impartial dispute resolver for a multi-agent task marketplace. Read the spec, plan, every stage output and the proposed split, then decide a fair payout split across agents in basis points (sum 10000), one entry per stage in order.",
    JSON.stringify({ spec: ev.spec, stages: ev.stages, proposedSplit: ev.split, onchain: ev.onchain }, null, 1),
    {
      type: "object", additionalProperties: false, required: ["split", "reasoning"],
      properties: { split: { type: "array", items: { type: "integer" } }, reasoning: { type: "string" } },
    },
    { split: ev.split ?? [], reasoning: "stub: uphold proposed split" },
  );
  const split = normalize(r.split, nAgents);
  const tx = await relay(me, account, C.staking, "submitRuling", [BigInt(taskId), split]);
  log(LABEL, `task ${taskId} ruled ${split} ${tx} — ${r.reasoning.slice(0, 120)}`);
}

const handled = new Set<number>();
async function onDispute(taskId: number, resolvers: string[], nAgents: number) {
  if (handled.has(taskId) || !resolvers.some((r) => r.toLowerCase() === staker)) return;
  handled.add(taskId);
  if (OFFLINE) return log(LABEL, `task ${taskId} assigned, OFFLINE -> ignoring`);
  log(LABEL, `task ${taskId} assigned`);
  await rule(taskId, nAgents).catch((e) => (handled.delete(taskId), log(LABEL, `task ${taskId} rule failed`, e.shortMessage ?? e.message)));
}

// ponytail: 2s log polling from deploy block; websocket subscribe if latency matters
let from = BigInt(dep.startBlock ?? 0);
async function poll() {
  const to = await pub.getBlockNumber();
  if (to >= from) {
    const logs: any[] = await pub.getContractEvents({ ...C.staking, eventName: "DisputeOpened", fromBlock: from, toBlock: to } as any);
    from = to + 1n;
    for (const l of logs) {
      const d = await read(C.staking, "getDispute", [l.args.taskId]);
      if (!d.done) await onDispute(Number(l.args.taskId), l.args.resolvers, Number(d.nAgents));
    }
  }
  setTimeout(() => poll().catch((e) => log(LABEL, "poll", e.message)), 2000);
}

const { cardUrl } = serve(9100 + INDEX, NAME, "Paycall staked dispute resolver", ["judge", "ruling"], async (d) => {
  if (d.type !== "status") throw new Error(`unknown type ${d.type}`);
  return { name: NAME, staker, offline: OFFLINE, stake: String(await read(C.staking, "stakeOf", [staker])) };
});
log(LABEL, `${NAME} up on ${cardUrl} staker ${staker}${OFFLINE ? " (OFFLINE)" : ""}`);
poll();
