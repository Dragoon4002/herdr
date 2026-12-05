// demo agents: wallet = Bloxchain account from relayer bootstrap. RESOLVER_ACCOUNT_<i> set -> Bloxchain account, else EOA
import { namehash, parseEther } from "viem";
import { C, DEMO_AGENTS, agentName, cardUrlFor, governed, log, read, relay, resolverName, resolverPort, send, setOwnText, wallet } from "./lib.ts";

const env = process.env;
const platform = wallet(env.DEPLOYER_KEY || 0); // registry owner: may write any record

for (const [role, a] of Object.entries(DEMO_AGENTS)) {
  const w = wallet(a.key);
  const node = namehash(agentName(role));
  if ((await read(C.registry, "agentOfNode", [node])) > 0n) continue;
  const acct = await governed(role);
  const runtime = wallet(acct.operatorIndex).account!.address;
  await send(w, C.registry, "registerHostedAgent", [role, role.slice(0, 4).toUpperCase(), acct.address, runtime, cardUrlFor(a.port), a.skills, a.price]);
  await setOwnText(w, agentName(role), "connectors", a.connectors);
  await setOwnText(w, agentName(role), "image", `paycall/${role}:dev`); // built under agents/hosted
  log("seed", `${agentName(role)} wallet ${acct.address} runtime ${runtime}`);
}

for (const i of [1, 2, 3]) {
  const w = wallet(3 + i);
  const label = `resolver-${i}`;
  const acct = env[`RESOLVER_ACCOUNT_${i}`] || undefined;
  const staker = acct ?? w.account!.address;
  const node = namehash(resolverName(label));
  if ((await read(C.registry, "resolverNode", [staker])) === "0x" + "0".repeat(64)) {
    await send(w, C.registry, "registerResolver", [label, staker]);
    await send(platform, C.registry, "setText", [node, "a2a", cardUrlFor(resolverPort(i))]);
  }
  const STAKE = parseEther("100");
  if ((await read(C.staking, "stakeOf", [staker])) >= STAKE) continue; // < STAKE after slash -> top up
  if (acct && (await read(C.plat, "balanceOf", [acct])) < STAKE) await send(w, C.plat, "transfer", [acct, STAKE]);
  await relay(w, acct, C.plat, "approve", [C.staking.address, STAKE]);
  await relay(w, acct, C.staking, "stake", []);
  log("seed", `${resolverName(label)} staked to 100 PLAT from ${staker}`);
}
log("seed", "done");
