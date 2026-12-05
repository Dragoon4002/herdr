// Keeper: every 3s, finalize SplitProposed tasks past approval window; resolve disputes once all ruled or past ruling window.
import { C, TASK_STATES, log, pub, read, send, wallet } from "../../agents/lib.ts";

const me = wallet(process.env.KEEPER_KEY || 8); // anvil #8 (= bloxchain recovery addr, only pays gas): anyone may call
const SPLIT_PROPOSED = TASK_STATES.indexOf("SplitProposed"), DISPUTED = TASK_STATES.indexOf("Disputed");

async function tick() {
  const now = (await pub.getBlock()).timestamp;
  const n = Number(await read(C.escrow, "taskCount"));
  for (let id = 1n; id <= BigInt(n); id++) {
    const t = await read(C.escrow, "getTask", [id]);
    if (t.state === SPLIT_PROPOSED && now > t.deadline) {
      log("keeper", `finalize task ${id}`, await send(me, C.escrow, "finalize", [id]));
    } else if (t.state === DISPUTED) {
      const d = await read(C.staking, "getDispute", [id]);
      if (d.done) continue;
      const ruled = await Promise.all(d.resolvers.map((r: string) => read(C.staking, "rulingOf", [id, r]).then((x: unknown[]) => x.length > 0)));
      if (ruled.every(Boolean) || now > d.deadline) log("keeper", `resolve dispute ${id}`, await send(me, C.staking, "resolve", [id]));
    }
  }
}
const loop = () => tick().catch((e) => log("keeper", e.shortMessage ?? e.message)).finally(() => setTimeout(loop, 3000));
log("keeper", `up as ${me.account!.address}`);
loop();
