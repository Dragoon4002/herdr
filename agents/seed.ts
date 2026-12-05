// Idempotent demo seed: register researcher/analyst/writer + resolver-1..3 in AgentRegistry (ENS subnames),
// set a2a records, resolvers stake 100 PLAT. bun agents/seed.ts
// Bloxchain: AGENT_ACCOUNT_<ROLE> = agent wallet, RESOLVER_ACCOUNT_<i> = resolver staker (else EOA).
import { namehash, parseEther } from "viem";
import { C, DEMO_AGENTS, agentName, cardUrlFor, log, read, relay, resolverName, send, wallet } from "./lib.ts";

const env = process.env;
const platform = wallet(env.DEPLOYER_KEY || 0); // registry owner: may write any record

for (const [role, a] of Object.entries(DEMO_AGENTS)) {
  const w = wallet(a.key);
  const node = namehash(agentName(role));
  if ((await read(C.registry, "agentOfNode", [node])) > 0n) continue;
  const owner = w.account!.address;
  const acct = env[`AGENT_ACCOUNT_${role.toUpperCase()}`] || owner;
  await send(w, C.registry, "registerAgent", [role, role.slice(0, 4).toUpperCase(), acct, owner, cardUrlFor(a.port), a.skills]);
  log("seed", `${agentName(role)} wallet ${acct}`);
}

for (const i of [1, 2, 3]) {
  const w = wallet(3 + i);
  const label = `resolver-${i}`;
  const acct = env[`RESOLVER_ACCOUNT_${i}`] || undefined;
  const staker = acct ?? w.account!.address;
  const node = namehash(resolverName(label));
  if ((await read(C.registry, "resolverNode", [staker])) === "0x" + "0".repeat(64)) {
    await send(w, C.registry, "registerResolver", [label, staker]);
    await send(platform, C.registry, "setText", [node, "a2a", cardUrlFor(9100 + i)]);
  }
  const STAKE = parseEther("100");
  if ((await read(C.staking, "stakeOf", [staker])) >= STAKE) continue; // < STAKE after slash -> top up
  if (acct && (await read(C.plat, "balanceOf", [acct])) < STAKE) await send(w, C.plat, "transfer", [acct, STAKE]);
  await relay(w, acct, C.plat, "approve", [C.staking.address, STAKE]);
  await relay(w, acct, C.staking, "stake", []);
  log("seed", `${resolverName(label)} staked to 100 PLAT from ${staker}`);
}
log("seed", "done");
