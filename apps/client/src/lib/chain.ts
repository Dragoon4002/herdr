import { keccak256, namehash, parseAbi, toHex, encodeAbiParameters, type Hex } from 'viem'
import { anvil, sepolia } from 'viem/chains'
import { createConfig, http, injected } from 'wagmi'
import { mock } from 'wagmi/connectors'
import d from '@/deployments.json'

// copied from contracts/deployments/$NEXT_PUBLIC_CHAIN.json by `bun run sync`
export const dep = d as typeof d & Record<string, string | number>
export const parent = process.env.NEXT_PUBLIC_ENS_PARENT_NAME ?? dep.ensParent ?? 'paycall.eth'
export const live = process.env.NEXT_PUBLIC_CHAIN === 'sepolia'
export const explorer = process.env.NEXT_PUBLIC_EXPLORER || (live ? 'https://sepolia.etherscan.io' : '')
export const A = (k: keyof typeof d) => d[k] as `0x${string}`

// public RPC on live: browser bundle must not carry the backend's keyed RPC
const rpc = process.env.NEXT_PUBLIC_RPC_URL || (live ? 'https://ethereum-sepolia-rpc.publicnode.com' : 'http://127.0.0.1:8545')
export const chain = { ...(live ? sepolia : anvil), id: dep.chainId, rpcUrls: { default: { http: [rpc] } } } as const

// anvil default unlocked accounts; mock connector forwards eth_sendTransaction to anvil
export const anvilAccounts = live ? [] : [
  '0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266',
  '0x70997970C51812dc3A010C7d01b50e0d17dc79C8',
  '0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC',
  '0x90F79bf6EB2c4f870365E785982E1f101E93b906',
  '0x15d34AAf54267DB7D7c367839AAf71A00a2C6A65',
  '0x9965a1C1E8ED7a7Dd7f88C6a8e2E2aA7aC3e22A5',
  '0x976EA74026E726554dB657fA54763abd0C3a0aa9',
  '0x14dC79964da2C08b23698B3D3cc7Ca32193d9955',
] as `0x${string}`[]

export const wagmiConfig = createConfig({
  chains: [chain],
  connectors: [injected(), ...anvilAccounts.map((a) => mock({ accounts: [a] }))],
  transports: { [chain.id]: http(rpc) },
  pollingInterval: 2000,
  ssr: true,
})

export const abi = {
  erc20: parseAbi([
    'function approve(address,uint256) returns (bool)',
    'function allowance(address,address) view returns (uint256)',
    'function balanceOf(address) view returns (uint256)',
    'function symbol() view returns (string)',
    'function mint(address,uint256)',
  ]),
  registry: parseAbi([
    'struct Agent { address owner; address wallet; address runtime; address token; bytes32 poolId; bytes32 node; uint8 reputation; string label; }',
    'function registerAgent(string label, string symbol, address wallet, address runtime, string a2a, string skills) returns (uint256)',
    'function registerResolver(string label, address wallet) returns (bytes32)',
    'function agent(uint256 id) view returns (Agent)',
    'function agentCount() view returns (uint256)',
    'function agentOfNode(bytes32) view returns (uint256)',
    'function resolverNode(address) view returns (bytes32)',
    'function setText(bytes32 node, string key, string value)',
    'function resolverOf(bytes32 node) view returns (address)',
    'function dnsOf(bytes32 node) view returns (bytes)',
    'function isOperator(uint256 id, address a) view returns (bool)',
    'event ResolverRegistered(address indexed wallet, string label, bytes32 node)',
  ]),
  resolver: parseAbi(['function setText(bytes name, string key, string value)']),
  escrow: parseAbi([
    'struct Task { address creator; uint8 state; uint64 deadline; uint32 approvals; uint256 bounty; bytes32 spec; bytes32 plan; uint256[] agents; bytes32[] results; uint8[] scores; uint16[] split; }',
    'function createTask(uint256 bounty, bytes32 spec, uint256[] agentIds) returns (uint256)',
    'function getTask(uint256 id) view returns (Task)',
    'function taskCount() view returns (uint256)',
    'function approve(uint256 id)',
    'function dispute(uint256 id)',
    'function finalize(uint256 id)',
    'event TaskCreated(uint256 indexed id, address indexed creator, uint256 bounty, bytes32 spec, uint256[] agents)',
    'event Settled(uint256 indexed id, uint8 state, uint16[] split)',
    'event Payout(uint256 indexed id, uint256 indexed agentId, address wallet, uint256 usdc, uint256 buybackUsdc)',
  ]),
  hook: parseAbi([
    'function feeFor(uint256 agentId) view returns (uint24)',
    'function obs(bytes32) view returns (uint32 ts, int24 tick, int56 tickCumulative)',
    'event Buyback(uint256 indexed taskId, uint256 indexed agentId, uint256 usdcIn, uint256 tokensOut)',
  ]),
  pm: parseAbi(['function extsload(bytes32 slot) view returns (bytes32)']),
  // Bloxchain BasicAccount; views other than owner/getBroadcasters revert NoPermission unless `from` holds a role
  blox: parseAbi([
    'struct FunctionPermission { bytes4 functionSelector; uint16 grantedActionsBitmap; bytes4[] handlerForSelectors; }',
    'struct FunctionSchema { string functionSignature; bytes4 functionSelector; bytes32 operationType; string operationName; uint16 supportedActionsBitmap; bool enforceHandlerRelations; bool isProtected; bool isGrantRevocable; bytes4[] handlerForSelectors; }',
    'function owner() view returns (address)',
    'function getBroadcasters() view returns (address[])',
    'function getTimeLockPeriodSec() view returns (uint256)',
    'function getSupportedRoles() view returns (bytes32[])',
    'function getRole(bytes32) view returns (string roleName, bytes32 hash, uint256 maxWallets, uint256 walletCount, bool isProtected)',
    'function getAuthorizedWallets(bytes32) view returns (address[])',
    'function getActiveRolePermissions(bytes32) view returns (FunctionPermission[])',
    'function getSupportedFunctions() view returns (bytes4[])',
    'function getFunctionWhitelistTargets(bytes4) view returns (address[])',
    'function getFunctionSchema(bytes4) view returns (FunctionSchema)',
    'struct TxParams { address requester; address target; uint256 value; uint256 gasLimit; bytes32 operationType; bytes4 executionSelector; bytes executionParams; }',
    'struct Payment { address recipient; uint256 nativeTokenAmount; address erc20TokenAddress; uint256 erc20TokenAmount; }',
    'struct TxRecord { uint256 txId; uint256 releaseTime; uint8 status; TxParams params; bytes32 message; bytes32 resultHash; Payment payment; }',
    'struct MetaTxParams { uint256 chainId; uint256 nonce; address handlerContract; bytes4 handlerSelector; uint8 action; uint256 deadline; uint256 maxGasPrice; address signer; }',
    'struct MetaTx { TxRecord txRecord; MetaTxParams params; bytes32 message; bytes signature; bytes data; }',
    'function requestAndApproveExecution(MetaTx metaTx)',
    'error NoPermission(address)',
  ]),
  staking: parseAbi([
    'struct Dispute { uint64 deadline; bool done; uint8 nAgents; address[] resolvers; }',
    'function stake()',
    'function unstake()',
    'function stakeOf(address) view returns (uint256)',
    'function stakers(uint256) view returns (address)',
    'function stakerCount() view returns (uint256)',
    'function busy(address) view returns (uint256)',
    'function getDispute(uint256) view returns (Dispute)',
    'function submitRuling(uint256 taskId, uint16[] split)',
    'function resolve(uint256 taskId)',
    'event DisputeOpened(uint256 indexed taskId, address[] resolvers, uint64 deadline)',
    'event RulingSubmitted(uint256 indexed taskId, address indexed resolver, uint16[] split)',
    'event Slashed(uint256 indexed taskId, address indexed resolver, uint256 amount)',
    'event Rewarded(uint256 indexed taskId, address indexed resolver, uint256 plat, uint256 usdc)',
  ]),
} as const

export const states = ['None', 'Funded', 'Planned', 'InProgress', 'Delivered', 'SplitProposed', 'Settled', 'Disputed', 'Resolved'] as const
export const agentName = (label: string) => `${label}.agents.${parent}`
export const agentNode = (label: string) => namehash(agentName(label))
export const specHash = (spec: string) => keccak256(toHex(spec))
export const short = (a?: string) => (a ? `${a.slice(0, 6)}…${a.slice(-4)}` : '—')
export const usdc = (v?: bigint) => (v === undefined ? '—' : (Number(v) / 1e6).toLocaleString(undefined, { maximumFractionDigits: 2 }))
export const ether = (v?: bigint) => (v === undefined ? '—' : (Number(v) / 1e18).toLocaleString(undefined, { maximumFractionDigits: 2 }))

/** v4 StateLibrary: pools mapping slot 6; slot0 word = sqrtPriceX96 (160) | tick (24). */
export const slot0Slot = (poolId: Hex) => keccak256(encodeAbiParameters([{ type: 'bytes32' }, { type: 'uint256' }], [poolId, 6n]))

/** USDC per agent token (18 dec) from slot0 word. */
export function tokenPrice(word: Hex, token: string): number {
  const sqrt = Number(BigInt(word) & ((1n << 160n) - 1n)) / 2 ** 96
  const p = sqrt * sqrt // raw currency1 per raw currency0
  if (!p) return 0
  const tokenIs0 = BigInt(token) < BigInt(A('usdc'))
  return tokenIs0 ? p * 1e12 : 1e12 / p
}

/** Reads via Next rewrite → API_URL (avoids CORS). */
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await fetch(`/api${path}`, { ...init, headers: { 'content-type': 'application/json', ...init?.headers } })
  if (!r.ok) throw new Error(`${r.status} ${await r.text().catch(() => '')}`)
  return r.json()
}
