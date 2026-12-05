import { Agent } from "@mastra/core/agent";
import { createTool } from "@mastra/core/tools";
import { z } from "zod";
import { C, a2a, bps, dep, hasLLM, log, model, orchestratorCard, pub, read, relay, resolverName, resolverPort, serve, wallet } from "../lib.ts";

type Evidence = { spec: string; stages: unknown[]; split?: number[]; onchain: unknown; error?: string };

const env = process.env;
const INDEX = Number(env.INDEX || 1);
const LABEL = `resolver-${INDEX}`;
const NAME = resolverName(LABEL);
const OFFLINE = env.OFFLINE === "1";
const me = wallet(env.RESOLVER_KEY || 3 + INDEX); // anvil 4..6
const account = env.RESOLVER_ACCOUNT || undefined; // Bloxchain account = staker
const staker = (account ?? me.account!.address).toLowerCase();

const judge = new Agent({
  id: LABEL,
  name: NAME,
  instructions: "You are an impartial dispute resolver for a multi-agent task marketplace. Call read_evidence, weigh the spec, plan, " +
    "every stage output and the proposed split, then call submit_ruling once with a fair payout split in basis points (sum 10000), one entry per stage in order.",
  model,
});

async function rule(taskId: number, nAgents: number) {
  if ((await read(C.staking, "rulingOf", [BigInt(taskId), staker])).length) return;
  const evidence = async (): Promise<Evidence> => {
    const ev: Evidence = await a2a(await orchestratorCard(taskId), { type: "get_evidence", taskId });
    if (ev?.error) throw new Error(ev.error);
    return ev;
  };
  let ruled: Promise<string> | undefined;
  const submit = (weights: number[], reasoning: string) => (ruled ??= (async () => {
    const split = bps(weights, nAgents);
    const tx = await relay(me, account, C.staking, "submitRuling", [BigInt(taskId), split]);
    log(LABEL, `task ${taskId} ruled ${split} ${tx} — ${reasoning.slice(0, 120)}`);
    return tx;
  })());

  if (hasLLM) {
    const readEvidence = createTool({
      id: "read_evidence",
      description: "Dispute evidence: spec, plan, stage outputs, proposed split, onchain state.",
      inputSchema: z.object({}),
      execute: async () => evidence(),
    });
    const submitRuling = createTool({
      id: "submit_ruling",
      description: "Submit the ruling onchain (staking.submitRuling via relayer). split = bps per stage, sum 10000.",
      inputSchema: z.object({ split: z.array(z.number().int().min(0)), reasoning: z.string() }),
      execute: async ({ split, reasoning }) => ({ tx: await submit(split, reasoning) }),
    });
    // weaker models sometimes answer in text or emit a broken tool call; rerun (max 3)
    for (let i = 0; i < 3 && !ruled; i++)
      await judge.generate(`Resolve the dispute on task ${taskId} (${nAgents} stages).`, { maxSteps: 5, toolsets: { dispute: { read_evidence: readEvidence, submit_ruling: submitRuling } } })
        .catch((e) => log(LABEL, `run ${i + 1} failed: ${e.message.slice(0, 120)}`));
    if (!ruled) throw new Error("model did not submit_ruling");
  } else {
    const ev = await evidence();
    await submit(ev.split ?? [], "stub: uphold proposed split");
  }
  await ruled;
}

const handled = new Set<number>();
async function onDispute(taskId: number, resolvers: readonly string[], nAgents: number) {
  if (handled.has(taskId) || !resolvers.some((r) => r.toLowerCase() === staker)) return;
  handled.add(taskId);
  if (OFFLINE) return log(LABEL, `task ${taskId} assigned, OFFLINE -> ignoring`);
  log(LABEL, `task ${taskId} assigned`);
  await rule(taskId, nAgents).catch((e) => (handled.delete(taskId), log(LABEL, `task ${taskId} rule failed`, e.shortMessage ?? e.message)));
}

// ponytail: 2s log polling from deploy block; websocket subscribe if latency matters
let from = BigInt(dep.startBlock ?? 0);
async function poll() {
  const head = await pub.getBlockNumber();
  const to = head < from + 9n ? head : from + 9n; // Alchemy free tier: 10-block getLogs
  if (to >= from) {
    const logs = await pub.getContractEvents({ ...C.staking, eventName: "DisputeOpened", fromBlock: from, toBlock: to });
    from = to + 1n;
    for (const l of logs as unknown as { args: { taskId: bigint; resolvers: readonly string[] } }[]) {
      const d = await read(C.staking, "getDispute", [l.args.taskId]);
      if (!d.done) await onDispute(Number(l.args.taskId), l.args.resolvers, Number(d.nAgents));
    }
  }
}
const loop = () => poll().catch((e) => log(LABEL, "poll", e.message)).finally(() => setTimeout(loop, 2000));

const { cardUrl } = serve(resolverPort(INDEX), NAME, "Paycall staked dispute resolver", ["judge", "ruling"], async (d) => {
  if (d.type !== "status") throw new Error(`unknown type ${d.type}`);
  return { name: NAME, staker, offline: OFFLINE, stake: String(await read(C.staking, "stakeOf", [staker])) };
});
log(LABEL, `${NAME} up on ${cardUrl} staker ${staker}${OFFLINE ? " (OFFLINE)" : ""}`);
loop();
