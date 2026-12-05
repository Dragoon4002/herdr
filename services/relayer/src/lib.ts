import { BaseError, createPublicClient, createWalletClient, decodeErrorResult, defineChain, http, type Address, type Hex, type PublicClient, type WalletClient } from 'viem';
import { mnemonicToAccount, privateKeyToAccount } from 'viem/accounts';
import official from '@bloxchain/contracts/official-deployed-addresses.json' with { type: 'json' };
import {
  ALL_ERROR_ABI, GuardController, basicFactorySendGasLimit, MetaTransactionSigner, RuntimeRBAC, TxAction, getOfficialAddress, getOfficialBasicMint, metaTxDeadlineFor,
  readInnerOutcomes, resolveOfficialNetwork, type MetaTransaction, type OfficialAddressesFile,
} from '@bloxchain/sdk';

const root = new URL('../../../', import.meta.url).pathname;
export const DEPLOYMENTS = process.env.DEPLOYMENTS ?? `${root}contracts/deployments/anvil.json`;
export const ACCOUNTS_FILE = process.env.ACCOUNTS_FILE ?? `${root}contracts/deployments/anvil.accounts.json`;

export const RPC_URL = process.env.RPC_URL ?? 'http://127.0.0.1:8545';
export const chain = defineChain({
  id: Number(process.env.CHAIN_ID ?? 31337),
  name: 'paycall',
  nativeCurrency: { decimals: 18, name: 'Ether', symbol: 'ETH' },
  rpcUrls: { default: { http: [RPC_URL] } },
});
export const client = createPublicClient({ chain, transport: http(RPC_URL) }) as PublicClient;

// anvil fork carries Sepolia's official catalog (same CreateX addresses everywhere)
const sepolia = resolveOfficialNetwork(official as OfficialAddressesFile, 11155111);
export const FACTORY = getOfficialBasicMint(sepolia).factory;
// live Sepolia mint needs ~77M gas (catalog overlay); anvil fork still prices it at ~16M under its 60M block cap
export const CLONE_GAS = chain.id === 11155111 ? basicFactorySendGasLimit(sepolia) : 16_777_216n;
export const GUARD_DEFS = getOfficialAddress(sepolia, 'GuardControllerDefinitions');
export const RBAC_DEFS = getOfficialAddress(sepolia, 'RuntimeRBACDefinitions');

// idx 0-9 funded EOAs; 10+ unfunded operator keys (gasless, sign only)
export const MNEMONIC = process.env.MNEMONIC || 'test test test test test test test test test test test junk';
export const hdKey = (i: number) => {
  const a = mnemonicToAccount(MNEMONIC, { addressIndex: i });
  return { address: a.address, key: `0x${Buffer.from(a.getHdKey().privateKey!).toString('hex')}` as Hex };
};
export const RELAYER_KEY = (process.env.RELAYER_KEY || hdKey(9).key) as Hex;
export const relayer = privateKeyToAccount(RELAYER_KEY);

export const wallet = (key: Hex): WalletClient =>
  createWalletClient({ account: privateKeyToAccount(key), chain, transport: http(RPC_URL) });

export const loadJson = async (p: string) => JSON.parse(await Bun.file(p).text());

// JSON can't carry bigint: these MetaTransaction fields are uint256
const BIG = new Set(['txId', 'releaseTime', 'value', 'gasLimit', 'nativeTokenAmount', 'erc20TokenAmount', 'chainId', 'nonce', 'deadline', 'maxGasPrice']);
export const reviveMetaTx = (raw: string): { account?: string; kind?: Kind; metaTx?: MetaTransaction } => JSON.parse(raw, (k, v) => (BIG.has(k) && (typeof v === 'string' || typeof v === 'number') ? BigInt(v) : v));
export const toJson = (x: unknown) => JSON.stringify(x, (_, v) => (typeof v === 'bigint' ? v.toString() : v));

export async function signMeta(opts: {
  account: Address; signerKey: Hex; handlerSelector: Hex; target: Address;
  operationType: Hex; executionSelector: Hex; executionParams: Hex; gasLimit: bigint;
}): Promise<MetaTransaction> {
  const signer = privateKeyToAccount(opts.signerKey).address;
  const gc = new GuardController(client, undefined, opts.account, chain);
  const params = await gc.createMetaTxParams(
    opts.account, opts.handlerSelector, TxAction.SIGN_META_REQUEST_AND_APPROVE,
    await metaTxDeadlineFor(client, 3600), 0n, signer,
  );
  const s = new MetaTransactionSigner(client, undefined, opts.account, chain);
  const unsigned = await s.createUnsignedMetaTransactionForNew({
    requester: signer, target: opts.target, value: 0n, gasLimit: opts.gasLimit,
    operationType: opts.operationType, executionSelector: opts.executionSelector, executionParams: opts.executionParams,
  }, params);
  return s.signMetaTransaction(unsigned, signer, opts.signerKey);
}

export type Kind = 'execute' | 'guardConfig' | 'roleConfig';

// no simulation: rejected calls still land onchain (demo). Gas limits are caps: live Sepolia state gas runs ~4x anvil's
export async function broadcast(account: Address, metaTx: MetaTransaction, kind: Kind = 'execute') {
  const w = wallet(RELAYER_KEY);
  const opts = { from: relayer.address, gas: metaTx.txRecord.params.gasLimit + 10_000_000n, simulationMode: 'skip' as const };
  const gc = new GuardController(client, w, account, chain);
  const res = kind === 'roleConfig' ? await new RuntimeRBAC(client, w, account, chain).roleConfigBatchRequestAndApprove(metaTx, opts)
    : kind === 'guardConfig' ? await gc.guardConfigBatchRequestAndApprove(metaTx, opts)
    : await gc.requestAndApproveExecution(metaTx, opts);
  const receipt = await res.wait();
  const inner = readInnerOutcomes(receipt).map((o) => ({ txId: o.txId, status: o.statusName }));
  return { hash: res.hash as Hex, status: receipt.status as string, inner, error: receipt.status === 'reverted' ? await revertReason(res.hash) : undefined };
}

// replay reverted tx at parent block, decode Bloxchain custom error
async function revertReason(hash: Hex) {
  const tx = await client.getTransaction({ hash });
  try {
    await client.call({ account: tx.from, to: tx.to!, data: tx.input, gas: tx.gas, blockNumber: tx.blockNumber! - 1n });
  } catch (e) {
    const data = (e instanceof BaseError ? e.walk((x) => typeof (x as { data?: unknown }).data === 'string') as { data?: Hex } | null : null)?.data;
    try { const d = decodeErrorResult({ abi: ALL_ERROR_ABI, data: data! }); return `${d.errorName}(${(d.args ?? []).join(',')})`; } catch { return data ?? 'reverted'; }
  }
  return 'reverted';
}
