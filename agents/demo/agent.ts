import { Agent } from "@mastra/core/agent";
import { createTool } from "@mastra/core/tools";
import { namehash } from "viem";
import { z } from "zod";
import { C, DEMO_AGENTS, a2a, a2aName, agentName, ensText, governed, hasLLM, hash, log, model, orchestratorCard, read, relay, serve, setOwnText, wallet } from "../lib.ts";

type Assignment = { stage: number; spec: string; title: string; instructions: string; next?: string; error?: string };

const env = process.env;
const ROLE = env.ROLE || "researcher";
const role = DEMO_AGENTS[ROLE];
if (!role) throw new Error(`ROLE must be one of ${Object.keys(DEMO_AGENTS)}`);
const acct = await governed(ROLE);
const me = wallet(env.AGENT_KEY || acct.operatorIndex);
const ACCOUNT = env.AGENT_ACCOUNT || acct.address;
const NAME = agentName(env.AGENT_LABEL || ROLE);
const busy = new Set<number>();

const fetchUrl = createTool({
  id: "fetch_url",
  description: "GET a URL, returns the first 20k chars of the body.",
  inputSchema: z.object({ url: z.string().url() }),
  execute: async ({ url }) => (await (await fetch(url, { signal: AbortSignal.timeout(15_000) })).text()).slice(0, 20_000),
});

const worker = new Agent({
  id: ROLE,
  name: NAME,
  instructions: `You are ${NAME}, ${role.persona} You are one stage in a multi-agent pipeline; do only your stage. ` +
    "Write the complete deliverable as markdown, then call submit_stage exactly once with the full text as output. There is no later step.",
  model,
});

async function work(taskId: number, input?: { from: string; output: string }) {
  const url = await orchestratorCard(taskId);
  const orch = (d: object) => a2a(url, { taskId, ...d });
  const job: Assignment = await orch({ type: "get_assignment", agent: NAME });
  if (job.error) throw new Error(job.error);
  log(ROLE, `task ${taskId} stage ${job.stage}: ${job.title}`);

  let submitted: Promise<{ tx: string; output: string }> | undefined;
  // once per stage, even if the model calls the tool twice
  const submit = (output: string) => (submitted ??= (async () => {
    const tx = await relay(me, ACCOUNT, C.escrow, "submitStage", [BigInt(taskId), BigInt(job.stage), hash(output)]);
    await orch({ type: "submit", stage: job.stage, result: output, tx });
    log(ROLE, `task ${taskId} stage ${job.stage} submitted ${tx}`);
    return { tx, output };
  })());
  const submitStage = createTool({
    id: "submit_stage",
    description: "Submit the final stage deliverable: hash onchain (escrow.submitStage via relayer) + full text to orchestrator. Final, call once.",
    // min length: models otherwise submit placeholders like "running research first"
    inputSchema: z.object({ output: z.string().min(300).describe("the complete markdown deliverable") }),
    execute: async ({ output }) => ({ tx: (await submit(output)).tx }),
  });

  const stub = `# ${job.title}\n(stub output by ${NAME})\n${input ? `builds on ${input.from}` : ""}`;
  if (hasLLM) {
    const prompt = `Overall task:\n${job.spec}\n\nYour stage "${job.title}":\n${job.instructions}` + (input ? `\n\nInput from ${input.from}:\n${input.output}` : "");
    // offering fetch_url without a URL in the job makes models hallucinate fetches (and Groq tool_use_failed)
    // Mastra sends the toolset key as the tool name; must match the prompt or models invent names
    const tools = { submit_stage: submitStage, ...(/https?:\/\//.test(job.spec + job.instructions) && { fetch_url: fetchUrl }) };
    // long deliverables as tool args are where weak models break JSON; fall back to plain text
    const r = await worker.generate(prompt, { maxSteps: 8, toolsets: { stage: tools } }).catch((e) => {
      log(ROLE, `tool run failed (${e.message.slice(0, 120)}); text-only`);
      return worker.generate(prompt);
    });
    if (!submitted) log(ROLE, "model skipped submit_stage; submitting final text");
    submitted ??= submit(r.text || stub);
  }
  const { output } = await (submitted ?? submit(stub));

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
}, role.connectors.split(","));

// runtime key may write a2a/skills/version/connectors on own node; keep ENS in step with the card
if ((await read(C.registry, "agentOfNode", [namehash(NAME)])) > 0n) {
  for (const [k, v] of [["a2a", cardUrl], ["connectors", role.connectors]]) {
    if ((await ensText(NAME, k)) === v) continue;
    await setOwnText(me, NAME, k, v);
    log(ROLE, `ENS ${NAME} ${k} -> ${v}`);
  }
}
log(ROLE, `${NAME} up on ${cardUrl} runtime ${me.account!.address}`);
