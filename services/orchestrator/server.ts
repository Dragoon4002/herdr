// Orchestrator: A2A server :8081. POST /run {taskId, spec?} -> Claude plan -> setPlan onchain -> kick stage 0.
// A2A data msgs: get_assignment {taskId, agent} | submit {taskId, stage, result} | get_evidence {taskId}.
// Scores each stage with Claude as judge, proposes split onchain when all delivered.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
import { C, ROOT, a2aName, agentName, claude, ensText, hash, log, read, send, serve, taskName, wallet } from "../../agents/lib.ts";

const env = process.env;
const PORT = Number(env.ORCHESTRATOR_PORT ?? 8081);
const me = wallet(env.ORCHESTRATOR_KEY ?? env.DEPLOYER_KEY ?? 0); // must equal escrow.orchestrator
const STATE = env.ORCH_STATE ?? `${ROOT}.data/orchestrator.json`;
const ESCROW_STATE = ["None", "Funded", "Planned", "InProgress", "Delivered", "SplitProposed", "Settled", "Disputed", "Resolved"];

type Stage = { agent: string; title: string; instructions: string; result?: string; score?: number; rationale?: string };
type T = { taskId: number; spec: string; planHash?: string; stages: Stage[]; split?: number[]; txs: Record<string, string> };
const tasks: Record<number, T> = existsSync(STATE) ? JSON.parse(readFileSync(STATE, "utf8")) : {};
const save = () => (mkdirSync(dirname(STATE), { recursive: true }), writeFileSync(STATE, JSON.stringify(tasks, null, 1)));

const getTask = async (id: number) => {
  const t = await read(C.escrow, "getTask", [BigInt(id)]);
  return { ...t, stateName: ESCROW_STATE[t.state] };
};

async function plan(id: number, spec: string): Promise<T> {
  const t = await getTask(id);
  if (t.stateName !== "Funded") throw new Error(`task ${id} is ${t.stateName}`);
  if (hash(spec) !== t.spec) throw new Error("spec does not match onchain spec hash");
  const team = await Promise.all(t.agents.map(async (aid: bigint) => {
    const a = await read(C.registry, "agent", [aid]);
    const name = agentName(a.label);
    return { name, skills: await ensText(name, "skills") };
  }));
  const schema = {
    type: "object", additionalProperties: false, required: ["stages"],
    properties: {
      stages: {
        type: "array",
        items: { type: "object", additionalProperties: false, required: ["title", "instructions"], properties: { title: { type: "string" }, instructions: { type: "string" } } },
      },
    },
  };
  const out = await claude(
    "You are the planner of an agent marketplace. Split the task into sequential stages, exactly one per agent, in the given order. Each stage's output is handed to the next agent. Instructions must be concrete and self-contained.",
    `Task spec:\n${spec}\n\nAgents in order:\n${team.map((a, i) => `${i}. ${a.name} skills: ${a.skills}`).join("\n")}\n\nReturn exactly ${team.length} stages.`,
    schema,
    { stages: team.map((a, i) => ({ title: `stage ${i}`, instructions: `As ${a.name}, do your part of: ${spec}` })) },
  );
  if (out.stages.length !== team.length) throw new Error(`planner returned ${out.stages.length} stages, need ${team.length}`);
  const task: T = { taskId: id, spec, stages: out.stages.map((s, i) => ({ agent: team[i].name, ...s })), txs: {} };
  task.planHash = hash(JSON.stringify(task.stages));
  task.txs.setPlan = await send(me, C.escrow, "setPlan", [BigInt(id), task.planHash]);
  try {
    // publish own A2A endpoint on the task's ENS name (platform-writable record)
    task.txs.ensA2a = await send(me, C.registry, "setText", [await read(C.registry, "taskNode", [BigInt(id)]), "a2a", card]);
  } catch (e: any) {
    log("orch", "ens a2a write failed (agents fall back to ORCHESTRATOR_URL)", e.shortMessage ?? e.message);
  }
  tasks[id] = task;
  save();
  return task;
}

async function judge(task: T, i: number) {
  const s = task.stages[i];
  const r = await claude(
    "You are a strict judge scoring one stage of a multi-agent task. Score 0-100 for how well the output fulfils the stage instructions and serves the overall task.",
    `Task spec:\n${task.spec}\n\nStage ${i} (${s.agent}) "${s.title}":\n${s.instructions}\n\nOutput:\n${s.result}`,
    { type: "object", additionalProperties: false, required: ["score", "rationale"], properties: { score: { type: "integer" }, rationale: { type: "string" } } },
    { score: 80, rationale: "stub judge" },
  );
  s.score = Math.max(0, Math.min(100, Math.round(r.score)));
  s.rationale = r.rationale;
  save();
}

/** bps proportional to scores, sums to 10_000 (dust to last). */
function splitOf(scores: number[]): number[] {
  const total = scores.reduce((a, b) => a + b, 0);
  const bps = scores.map((s) => (total ? Math.floor((s * 10_000) / total) : Math.floor(10_000 / scores.length)));
  bps[bps.length - 1] += 10_000 - bps.reduce((a, b) => a + b, 0);
  return bps;
}

async function maybePropose(task: T) {
  if (task.split || task.stages.some((s) => s.score === undefined)) return;
  if ((await getTask(task.taskId)).stateName !== "Delivered") return;
  task.split = splitOf(task.stages.map((s) => s.score!));
  save(); // claim before tx so concurrent submits don't double-propose
  try {
    task.txs.proposeSplit = await send(me, C.escrow, "proposeSplit", [BigInt(task.taskId), task.stages.map((s) => s.score!), task.split]);
  } catch (e) {
    delete task.split; // release claim so next submit/retry can propose
    throw e;
  } finally {
    save();
  }
  log("orch", `task ${task.taskId} split proposed`, task.split);
}

async function onA2A(d: any) {
  const task = tasks[d.taskId];
  if (!task) throw new Error(`unknown task ${d.taskId}`);
  if (d.type === "get_assignment") {
    const i = task.stages.findIndex((s) => s.agent === d.agent);
    if (i < 0) throw new Error(`${d.agent} not on task ${d.taskId}`);
    const s = task.stages[i];
    return { taskId: task.taskId, stage: i, spec: task.spec, title: s.title, instructions: s.instructions, next: task.stages[i + 1]?.agent ?? null };
  }
  if (d.type === "submit") {
    const s = task.stages[d.stage];
    const onchain = (await getTask(task.taskId)).results[d.stage];
    if (!s || onchain !== hash(d.result)) throw new Error("result hash not submitted onchain");
    s.result = d.result;
    save();
    log("orch", `task ${task.taskId} stage ${d.stage} received from ${s.agent}`);
    judge(task, d.stage).then(() => maybePropose(task)).catch((e) => log("orch", "judge/propose failed", e.message));
    return { ok: true };
  }
  if (d.type === "get_evidence") return { ...task, onchain: await getTask(task.taskId).then((t) => ({ state: t.stateName, results: t.results, split: t.split.map(Number) })) };
  throw new Error(`unknown type ${d.type}`);
}

const { app, cardUrl: card } = serve(PORT, "paycall-orchestrator", "Plans tasks into stages, serves assignments, judges results", ["plan", "assign", "judge"], onA2A);

app.post("/run", async (req, res) => {
  const id = Number(req.body?.taskId);
  try {
    if (tasks[id]) {
      res.json(tasks[id]);
      // re-kick is idempotent (agents dedupe per task)
      return a2aName(tasks[id].stages[0].agent, { type: "task_ready", taskId: id }).catch(() => {});
    }
    let spec: string | undefined = req.body?.spec;
    if (!spec && env.API_URL) spec = (await fetch(`${env.API_URL}/tasks/${id}`).then((r) => r.json()).catch(() => ({})))?.spec;
    if (!spec) return res.status(400).json({ error: "spec text required (body.spec or API_URL /tasks/:id .spec)" });
    const task = await plan(id, spec);
    res.json(task);
    log("orch", `task ${id} planned ${task.planHash}; kicking ${task.stages[0].agent}`);
    a2aName(task.stages[0].agent, { type: "task_ready", taskId: id }).catch((e) => log("orch", "kick failed", e.message));
  } catch (e: any) {
    res.status(400).json({ error: e.shortMessage ?? e.message });
  }
});
app.get("/tasks/:id", (req, res) => (tasks[+req.params.id] ? res.json(tasks[+req.params.id]) : res.status(404).json({ error: "not found" })));

log("orch", `A2A on ${card}, orchestrator ${me.account!.address}, task ENS ${taskName("<id>")}`);
