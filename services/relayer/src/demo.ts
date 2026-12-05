import { encodeFunctionData, type ContractFunctionName, keccak256, namehash, parseAbi, parseUnits, toBytes, type Address, type Hex } from 'viem';
import { generatePrivateKey, privateKeyToAccount } from 'viem/accounts';
import { GUARD_CONTROLLER_FUNCTION_SELECTORS as GC } from '@bloxchain/sdk';
import { ACCOUNTS_FILE, DEPLOYMENTS, chain, client, hdKey, loadJson, signMeta, toJson, wallet } from './lib';

const RELAYER_URL = process.env.RELAYER_URL ?? 'http://127.0.0.1:8082';
const D = await loadJson(DEPLOYMENTS);
const A = await loadJson(ACCOUNTS_FILE);
const role = process.env.DEMO_AGENT ?? 'researcher';
const agent = A.accounts[role];
const operatorKey = hdKey(agent.operatorIndex).key;

const abi = parseAbi([
  'function agentOfNode(bytes32) view returns (uint256)',
  'struct Agent { address owner; address wallet; address runtime; address token; bytes32 poolId; bytes32 node; uint8 reputation; string label; }',
  'function agent(uint256) view returns (Agent)',
  'function mint(address,uint256)',
  'function approve(address,uint256) returns (bool)',
  'function balanceOf(address) view returns (uint256)',
  'function transfer(address,uint256) returns (bool)',
  'function createTask(uint256,bytes32,uint256[]) returns (uint256)',
  'function taskCount() view returns (uint256)',
  'function setPlan(uint256,bytes32)',
  'function submitStage(uint256,uint256,bytes32)',
]);
type Fn = ContractFunctionName<typeof abi>;
const send = async (key: Hex, to: Address, functionName: Fn, args: readonly unknown[]) => {
  const w = wallet(key);
  const hash = await w.sendTransaction({ account: w.account!, chain, to, data: encodeFunctionData({ abi, functionName, args } as any) });
  const r = await client.waitForTransactionReceipt({ hash, timeout: 600_000 });
  if (r.status !== 'success') throw new Error(`${functionName} reverted ${hash}`);
};
const read = (address: Address, functionName: Fn, args: readonly unknown[] = []) => client.readContract({ address, abi, functionName, args } as any) as Promise<bigint>;

const creatorKey = hdKey(7).key, orchKey = (process.env.ORCHESTRATOR_KEY || process.env.DEPLOYER_KEY || hdKey(0).key) as Hex;
const label = `${role}.agents.${D.ensParent}`;
const agentId = await read(D.registry, 'agentOfNode', [namehash(label)]);
const reg = agentId ? ((await client.readContract({ address: D.registry, abi, functionName: 'agent', args: [agentId] })) as { wallet: Address }) : undefined;
if (reg?.wallet.toLowerCase() !== agent.address.toLowerCase()) throw new Error(`${label} not registered with governed account ${agent.address}: run seed`);
await send(creatorKey, D.usdc, 'mint', [privateKeyToAccount(creatorKey).address, parseUnits('100', 6)]);
await send(creatorKey, D.usdc, 'approve', [D.escrow, parseUnits('100', 6)]);
await send(creatorKey, D.escrow, 'createTask', [parseUnits('100', 6), keccak256(toBytes('demo spec')), [agentId]]);
const taskId = await read(D.escrow, 'taskCount');
await send(orchKey, D.escrow, 'setPlan', [taskId, keccak256(toBytes('demo plan'))]);
await send(creatorKey, D.usdc, 'mint', [agent.address, parseUnits('10', 6)]); // so a rejected transfer isn't a balance issue
console.log(`setup: agent #${agentId} ${label} (wallet ${agent.address}), task #${taskId} planned`);

async function governed(target: Address, functionName: Fn, args: readonly unknown[], operation: string) {
  const data = encodeFunctionData({ abi, functionName, args } as any);
  const metaTx = await signMeta({
    account: agent.address, signerKey: operatorKey, handlerSelector: GC.REQUEST_AND_APPROVE_EXECUTION_SELECTOR, target,
    operationType: keccak256(toBytes(operation)), executionSelector: data.slice(0, 10) as Hex, executionParams: `0x${data.slice(10)}`, gasLimit: 3_000_000n,
  });
  const res = await fetch(`${RELAYER_URL}/meta-tx`, { method: 'POST', body: toJson({ account: agent.address, metaTx }) });
  const out = await res.json();
  if (!out.hash) throw new Error(`relayer: ${toJson(out)}`);
  return out as { hash: Hex; status: string; inner: { status: string }[]; error?: string };
}

const result = keccak256(toBytes('stage 0 result'));
const ok = await governed(D.escrow, 'submitStage', [taskId, 0n, result], 'submitStage');
const thief = privateKeyToAccount(generatePrivateKey()).address;
const bad = await governed(D.usdc, 'transfer', [thief, parseUnits('1', 6)], 'ERC20_TRANSFER');

console.log(`ALLOWED  escrow.submitStage(task ${taskId}) tx ${ok.hash} status=${ok.status} inner=${ok.inner.map((o) => o.status)}`);
console.log(`REJECTED usdc.transfer(${thief}) tx ${bad.hash} status=${bad.status} error=${bad.error}`);
const stolen = await read(D.usdc, 'balanceOf', [thief]);
if (ok.status !== 'success' || !ok.inner.some((o) => o.status === 'COMPLETED')) throw new Error('allowed call did not complete');
if (bad.status !== 'reverted' || stolen !== 0n) throw new Error('rejected call went through');
console.log(`check: stage result onchain, random addr USDC = ${stolen}. OK`);
