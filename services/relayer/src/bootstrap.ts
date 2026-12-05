// re-run reuses accounts already in ACCOUNTS_FILE; a redeploy only re-points their whitelist targets
import { encodeFunctionData, keccak256, parseAbi, parseUnits, toBytes, toFunctionSelector, type Address, type Hex } from 'viem';
import { privateKeyToAccount } from 'viem/accounts';
import {
  BasicFactory, EngineBlox, GUARD_CONTROLLER_FUNCTION_SELECTORS as GC, GUARD_CONTROLLER_OPERATION_TYPES as GC_OP,
  GuardConfigActionType, RUNTIME_RBAC_FUNCTION_SELECTORS as RB, RUNTIME_RBAC_OPERATION_TYPES as RB_OP, RoleConfigActionType, TxAction,
  encodeAddFunctionToRole, encodeAddTargetToWhitelist, encodeAddWallet, encodeCreateRole, encodeRegisterFunction, encodeRemoveTargetFromWhitelist,
  guardConfigBatchExecutionParams, roleConfigBatchExecutionParams,
} from '@bloxchain/sdk';
import { ACCOUNTS_FILE, CLONE_GAS, DEPLOYMENTS, FACTORY, GUARD_DEFS, RBAC_DEFS, broadcast, client, chain, hdKey, loadJson, relayer, signMeta, toJson, wallet } from './lib';

const D = await loadJson(DEPLOYMENTS);
const DAY = 86_400n;
const bit = (...a: number[]) => a.reduce((m, x) => m | (1 << x), 0);
const META_OPS = [TxAction.SIGN_META_REQUEST_AND_APPROVE, TxAction.EXECUTE_META_REQUEST_AND_APPROVE];
const HELD_OPS = [TxAction.EXECUTE_TIME_DELAY_REQUEST, TxAction.EXECUTE_TIME_DELAY_APPROVE, TxAction.EXECUTE_TIME_DELAY_CANCEL];
const TRANSFER = 'transfer(address,uint256)'; // built-in schema, never re-registered

type Call = { signature: string; target: Address };
type Spec = { name: string; kind: string; ownerIdx: number; operatorIdx?: number; role?: string; timelock: bigint; allowed: Call[]; held: Call[] };

// allowed = operator signs, instant; held = owner only, timelocked
const agent = (name: string, ownerIdx: number, operatorIdx: number): Spec => ({
  name, kind: 'agent', ownerIdx, operatorIdx, role: 'AGENT_OPERATOR', timelock: DAY,
  allowed: ['submitStage(uint256,uint256,bytes32)', 'approve(uint256)', 'dispute(uint256)'].map((signature) => ({ signature, target: D.escrow })),
  held: [{ signature: TRANSFER, target: D.usdc }],
});
const resolver = (name: string, ownerIdx: number, operatorIdx: number): Spec => ({
  name, kind: 'resolver', ownerIdx, operatorIdx, role: 'RESOLVER_OPERATOR', timelock: 3n * DAY,
  allowed: [
    { signature: 'stake()', target: D.staking },
    { signature: 'submitRuling(uint256,uint16[])', target: D.staking },
    { signature: 'approve(address,uint256)', target: D.plat }, // ponytail: guard can't pin spender=staking
  ],
  held: [{ signature: 'unstake()', target: D.staking }, { signature: TRANSFER, target: D.plat }],
});
const SPECS: Spec[] = [
  agent('researcher', 1, 10), agent('analyst', 2, 11), agent('writer', 3, 12),
  resolver('resolver-1', 4, 13), resolver('resolver-2', 5, 14), resolver('resolver-3', 6, 15),
  {
    name: 'creator', kind: 'creator', ownerIdx: 7, operatorIdx: 16, role: 'CREATOR_AGENT', timelock: DAY,
    allowed: [
      { signature: 'createTask(uint256,bytes32,uint256[])', target: D.escrow }, // ponytail: bounty threshold not enforced (guard can't read amounts)
      { signature: 'approve(uint256)', target: D.escrow },
      { signature: 'dispute(uint256)', target: D.escrow },
      { signature: 'approve(address,uint256)', target: D.usdc }, // also hosted-agent hire: approve(Billing)
      { signature: 'open(uint256,uint32)', target: D.billing },
      { signature: 'close(uint256)', target: D.billing },
    ],
    held: [{ signature: TRANSFER, target: D.usdc }],
  },
  // ponytail: single owner key; plan wants multi-approver. Param changes stay on escrow owner EOA for now.
  { name: 'protocol', kind: 'protocol', ownerIdx: 0, timelock: 7n * DAY, allowed: [], held: [{ signature: TRANSFER, target: D.usdc }, { signature: TRANSFER, target: D.plat }] },
];
const RECOVERY = hdKey(8).address;

const opName = (sig: string) => sig.slice(0, sig.indexOf('('));
const describe = (c: Call) => ({ ...c, selector: toFunctionSelector(c.signature), operationType: sig2op(c.signature) });
const sig2op = (sig: string) => (sig === TRANSFER ? keccak256(toBytes('ERC20_TRANSFER')) : keccak256(toBytes(opName(sig))));

async function mint(s: Spec, ownerKey: Hex): Promise<Address> {
  const owner = privateKeyToAccount(ownerKey).address;
  const f = new BasicFactory(client, wallet(ownerKey), FACTORY, chain, CLONE_GAS);
  const res = await f.cloneBlox(
    { initialOwner: owner, broadcaster: relayer.address, recovery: RECOVERY, timeLockPeriodSec: s.timelock },
    { from: owner, gas: CLONE_GAS, simulationMode: 'skip' },
  );
  const r = await res.wait();
  const acct = f.cloneAddressFromReceipt(r);
  if (r.status !== 'success' || !acct) throw new Error(`${s.name}: mint failed ${res.hash} (gasUsed ${r.gasUsed})`);
  console.log(`  mint ${s.name} -> ${acct}  tx ${res.hash} gas ${r.gasUsed}`);
  return acct;
}

function assertDone(label: string, r: Awaited<ReturnType<typeof broadcast>>) {
  if (r.status !== 'success' || !r.inner.some((o) => o.status === 'COMPLETED')) throw new Error(`${label} failed: ${toJson(r)}`);
  console.log(`  ${label} tx ${r.hash}`);
}

const pairKey = (c: { selector?: string; signature: string; target: string }) => `${c.selector ?? toFunctionSelector(c.signature)}:${c.target.toLowerCase()}`;
async function retarget(s: Spec, account: Address, ownerKey: Hex, prev: { allowed: Call[]; held: Call[] }) {
  const want = [...s.allowed, ...s.held], had = [...prev.allowed, ...prev.held];
  const wantKeys = new Set(want.map(pairKey)), hadKeys = new Set(had.map(pairKey));
  const entry = (type: GuardConfigActionType, c: Call, enc: typeof encodeAddTargetToWhitelist) =>
    ({ actionType: type, data: enc(client, GUARD_DEFS, toFunctionSelector(c.signature), c.target) });
  const guard = [
    ...had.filter((c) => !wantKeys.has(pairKey(c))).map((c) => entry(GuardConfigActionType.REMOVE_TARGET_FROM_WHITELIST, c, encodeRemoveTargetFromWhitelist)),
    ...want.filter((c) => !hadKeys.has(pairKey(c))).map((c) => entry(GuardConfigActionType.ADD_TARGET_TO_WHITELIST, c, encodeAddTargetToWhitelist)),
  ];
  if (!guard.length) return false;
  assertDone(`${s.name} retarget (${guard.length} actions)`, await broadcast(account, await signMeta({
    account, signerKey: ownerKey, target: account, handlerSelector: GC.GUARD_CONFIG_BATCH_META_SELECTOR,
    operationType: GC_OP.CONTROLLER_CONFIG_BATCH, executionSelector: GC.GUARD_CONFIG_BATCH_EXECUTE_SELECTOR,
    executionParams: guardConfigBatchExecutionParams(client, GUARD_DEFS, guard), gasLimit: 15_000_000n,
  }), 'guardConfig'));
  return true;
}

async function configure(s: Spec, account: Address, ownerKey: Hex, operator?: Address) {
  const registered = [...s.allowed, ...s.held].filter((c) => c.signature !== TRANSFER);
  const seen = new Set<string>();
  const guard = [
    ...registered.filter((c) => !seen.has(c.signature) && seen.add(c.signature)).map((c) => ({
      actionType: GuardConfigActionType.REGISTER_FUNCTION,
      data: encodeRegisterFunction(client, GUARD_DEFS, c.signature, opName(c.signature), s.held.includes(c) ? HELD_OPS : META_OPS),
    })),
    ...[...s.allowed, ...s.held].map((c) => ({
      actionType: GuardConfigActionType.ADD_TARGET_TO_WHITELIST,
      data: encodeAddTargetToWhitelist(client, GUARD_DEFS, toFunctionSelector(c.signature), c.target),
    })),
  ];
  assertDone(`${s.name} guard batch (${guard.length} actions)`, await broadcast(account, await signMeta({
    account, signerKey: ownerKey, target: account, handlerSelector: GC.GUARD_CONFIG_BATCH_META_SELECTOR,
    operationType: GC_OP.CONTROLLER_CONFIG_BATCH, executionSelector: GC.GUARD_CONFIG_BATCH_EXECUTE_SELECTOR,
    executionParams: guardConfigBatchExecutionParams(client, GUARD_DEFS, guard), gasLimit: 15_000_000n,
  }), 'guardConfig'));

  const add = (role: Hex, sel: Hex, bitmap: number, handlerForSelectors?: Hex[]) => ({
    actionType: RoleConfigActionType.ADD_FUNCTION_TO_ROLE,
    data: encodeAddFunctionToRole(client, RBAC_DEFS, role, { functionSelector: sel, grantedActionsBitmap: bitmap, handlerForSelectors }),
  });
  const roles = [];
  if (s.role && operator) {
    const rh = keccak256(toBytes(s.role));
    roles.push(
      { actionType: RoleConfigActionType.CREATE_ROLE, data: encodeCreateRole(client, RBAC_DEFS, s.role, 1n) },
      { actionType: RoleConfigActionType.ADD_WALLET, data: encodeAddWallet(client, RBAC_DEFS, rh, operator) },
      // requester-only: sign request-and-approve; no approve/cancel/execute (broadcast is relayer's)
      add(rh, GC.REQUEST_AND_APPROVE_EXECUTION_SELECTOR, bit(TxAction.SIGN_META_REQUEST_AND_APPROVE), [GC.REQUEST_AND_APPROVE_EXECUTION_SELECTOR]),
      ...s.allowed.map((c) => add(rh, toFunctionSelector(c.signature), bit(TxAction.SIGN_META_REQUEST_AND_APPROVE))),
      ...s.allowed.map((c) => add(EngineBlox.BROADCASTER_ROLE, toFunctionSelector(c.signature), bit(TxAction.EXECUTE_META_REQUEST_AND_APPROVE))),
    );
  }
  const heldSels = [...new Set(s.held.map((c) => toFunctionSelector(c.signature)))];
  roles.push(...heldSels.map((sel) => add(EngineBlox.OWNER_ROLE, sel, bit(...HELD_OPS))));
  assertDone(`${s.name} role batch (${roles.length} actions)`, await broadcast(account, await signMeta({
    account, signerKey: ownerKey, target: account, handlerSelector: RB.ROLE_CONFIG_BATCH_META_SELECTOR,
    operationType: RB_OP.ROLE_CONFIG_BATCH, executionSelector: RB.ROLE_CONFIG_BATCH_EXECUTE_SELECTOR,
    executionParams: roleConfigBatchExecutionParams(client, RBAC_DEFS, roles), gasLimit: 15_000_000n,
  }), 'roleConfig'));
}

const ERC20 = parseAbi(['function mint(address,uint256)']);
async function fund(s: Spec, account: Address) {
  const deployer = wallet((process.env.DEPLOYER_KEY || hdKey(0).key) as Hex);
  const send = (token: Address, amt: bigint) => deployer.sendTransaction({
    account: deployer.account!, chain, to: token, data: encodeFunctionData({ abi: ERC20, functionName: 'mint', args: [account, amt] }),
  }).then((h) => client.waitForTransactionReceipt({ hash: h, timeout: 600_000 }));
  if (s.kind === 'creator') await send(D.usdc, parseUnits('100000', 6));
  if (s.kind === 'resolver') await send(D.plat, parseUnits('500', 18));
}

const file = (await Bun.file(ACCOUNTS_FILE).exists()) ? await loadJson(ACCOUNTS_FILE) : null;
const out = file?.chainId === chain.id ? { ...file, escrow: D.escrow } : { chainId: chain.id, escrow: D.escrow, factory: FACTORY, relayer: relayer.address, recovery: RECOVERY, accounts: {} as Record<string, unknown> };
const only = process.argv.slice(2);

for (const s of SPECS.filter((x) => !only.length || only.includes(x.name))) {
  const prev = out.accounts[s.name];
  const ownerKey = hdKey(s.ownerIdx).key;
  // owner check, not getCode: fork may hold someone else's clone at a stale address (no code -> read throws -> null)
  const ownedByUs = prev &&
    (await client.readContract({ address: prev.address, abi: parseAbi(['function owner() view returns (address)']), functionName: 'owner' }).catch(() => null)) === privateKeyToAccount(ownerKey).address;
  const op = s.operatorIdx === undefined ? undefined : hdKey(s.operatorIdx);
  let address: Address;
  if (ownedByUs) {
    address = prev.address;
    if (!(await retarget(s, address, ownerKey, prev))) { console.log(`skip ${s.name} (${address})`); continue; }
  } else {
    console.log(`${s.name}:`);
    address = await mint(s, ownerKey);
    await configure(s, address, ownerKey, op?.address);
  }
  await fund(s, address);
  out.accounts[s.name] = {
    kind: s.kind, address,
    owner: privateKeyToAccount(ownerKey).address, ownerIndex: s.ownerIdx,
    operator: op?.address ?? null, operatorIndex: s.operatorIdx ?? null, // key = MNEMONIC at this index
    role: s.role ?? null, roleHash: s.role ? keccak256(toBytes(s.role)) : null, timelockSec: Number(s.timelock),
    allowed: s.allowed.map(describe), held: s.held.map(describe),
  };
  await Bun.write(ACCOUNTS_FILE, JSON.stringify(out, null, 2) + '\n');
}
console.log(`wrote ${ACCOUNTS_FILE}`);
