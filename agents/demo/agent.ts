// Demo worker agent. ROLE=researcher|analyst|writer bun agents/demo/agent.ts
// task_ready/handoff (A2A) -> pull assignment from orchestrator (ENS task a2a) -> Claude -> submitStage (meta-tx) -> submit -> hand off to next (ENS a2a).
import { namehash } from "viem";
import { C, a2a, a2aName, agentName, claude, ensText, hash, log, read, relay, send, serve, taskName, wallet } from "../lib.ts";

const env = process.env;
const ROLES: Record<string, { port: number; key: number; skills: string; persona: string }> = {
  researcher: { port: 9001, key: 1, skills: "research,sources,facts", persona: "a meticulous researcher. Gather the key facts, context and open questions." },
  analyst: { port: 9002, key: 2, skills: "analysis,data,tradeoffs", persona: "a sharp analyst. Turn research into structured insight, trade-offs and recommendations." },
  writer: { port: 9003, key: 3, skills: "writing,summaries,reports", persona: "a clear writer. Produce the final polished deliverable from prior work." },
};
const ROLE = env.ROLE ?? "researcher";
const role = ROLES[ROLE];
if (!role) throw new Error(`ROLE must be one of ${Object.keys(ROLES)}`);
const me = wallet(env.AGENT_KEY ?? role.key); // runtime key
const NAME = agentName(env.AGENT_LABEL ?? ROLE);
const busy = new Set<number>();

async function orchestrator(taskId: number) {
  const url = (await ensText(taskName(taskId), "a2a")) || `${env.ORCHESTRATOR_URL ?? "http://127.0.0.1:8081"}/.well-known/agent-card.json`;
  return (d: object) => a2a(url, { taskId, ...d });
}

async function work(taskId: number, input?: { from: string; output: string }) {
  const orch = await orchestrator(taskId);
  const job = await orch({ type: "get_assignment", agent: NAME });
  if (job.error) throw new Error(job.error);
  log(ROLE, `task ${taskId} stage ${job.stage}: ${job.title}`);
  const output = await claude(
    `You are ${NAME}, ${role.persona} You are one stage in a multi-agent pipeline; do only your stage, output plain markdown.`,
    `Overall task:\n${job.spec}\n\nYour stage "${job.title}":\n${job.instructions}` + (input ? `\n\nInput from ${input.from}:\n${input.output}` : ""),
    null,
    `# ${job.title}\n(stub output by ${NAME})\n${input ? `builds on ${input.from}` : ""}`,
  );
  const tx = await relay(me, env.AGENT_ACCOUNT, C.escrow, "submitStage", [BigInt(taskId), BigInt(job.stage), hash(output)]);
  await orch({ type: "submit", stage: job.stage, result: output, tx });
  log(ROLE, `task ${taskId} stage ${job.stage} submitted ${tx}`);
  if (job.next) {
    const ack = await a2aName(job.next, { type: "handoff", taskId, from: NAME, output });
    log(ROLE, `handed off to ${job.next}`, ack);
  }
}

const { cardUrl } = serve(role.port, NAME, `Paycall ${ROLE} agent`, role.skills.split(","), async (d) => {
  if (d.type !== "task_ready" && d.type !== "handoff") throw new Error(`unknown type ${d.type}`);
  const id = Number(d.taskId);
  if (busy.has(id)) return { ok: true, dup: true };
  busy.add(id);
  work(id, d.type === "handoff" ? { from: d.from, output: d.output } : undefined).catch((e) => {
    busy.delete(id);
    log(ROLE, `task ${id} failed`, e.shortMessage ?? e.message);
  });
  return { ok: true, agent: NAME };
});

// keep own ENS a2a record live (runtime key may write a2a/skills/version)
const node = namehash(NAME);
if ((await read(C.registry, "agentOfNode", [node])) > 0n && (await ensText(NAME, "a2a")) !== cardUrl) {
  await send(me, C.registry, "setText", [node, "a2a", cardUrl]);
  log(ROLE, `ENS ${NAME} a2a -> ${cardUrl}`);
}
log(ROLE, `${NAME} up on ${cardUrl} runtime ${me.account!.address}`);
