# relayer

Bloxchain Broadcaster + account bootstrap. TS/bun (SDK forces TS). `@bloxchain/sdk` 2.0.2, `@bloxchain/contracts` 2.0.0, official BasicFactory `0xd0B7…8da8` (Sepolia catalog, present on the anvil fork).

```sh
bun install
bun run bootstrap          # needs anvil fork + contracts deployed; writes contracts/deployments/anvil.accounts.json
bun start                  # :8082
bun run demo               # needs relayer running; prints ALLOWED + REJECTED tx hashes
bun run check              # tsc
```
Env: `RPC_URL` (8545), `CHAIN_ID` (31337), `RELAYER_KEY` (default anvil #9), `DEPLOYER_KEY` (anvil #0), `RELAYER_PORT`, `ACCOUNTS_FILE`, `DEPLOYMENTS`, `ANVIL_MNEMONIC`, `RELAYER_URL`/`DEMO_AGENT` (demo).
`bun run bootstrap researcher creator` = only those. Re-run skips accounts already in the file with code onchain.

## Accounts (plan §2)
| name | owner (anvil idx) | operator role (idx) | allowed: operator signs, relayer broadcasts | held: owner-only, timelock | timelock |
|---|---|---|---|---|---|
| researcher/analyst/writer | 1/2/3 | AGENT_OPERATOR (10/11/12) | escrow `submitStage`, `approve(uint256)`, `dispute` | USDC `transfer` | 1d |
| resolver-1/2/3 | 4/5/6 | RESOLVER_OPERATOR (13/14/15) | staking `stake`, `submitRuling`; PLAT `approve` | staking `unstake`, PLAT `transfer` | 3d |
| creator | 7 | CREATOR_AGENT (16) | escrow `createTask`, `approve(uint256)`, `dispute`; USDC `approve` | USDC `transfer` | 1d |
| protocol | 0 | — | — | USDC, PLAT `transfer` | 7d |

Broadcaster = relayer (#9), recovery = #8. Operator keys = anvil mnemonic at `operatorIndex` (unfunded, sign only).
Operator roles are requester-only: `SIGN_META_REQUEST_AND_APPROVE` on allowed selectors + `requestAndApproveExecution` handler, nothing else. Broadcaster gets `EXECUTE_META_REQUEST_AND_APPROVE` on the same selectors. Anything else reverts onchain (`NoPermission`/`SignerNotAuthorized`/`TargetNotWhitelisted`).
Funding: creator 100k USDC, resolvers 500 PLAT.

## POST /meta-tx
```json
{ "account": "0x…", "kind": "execute|guardConfig|roleConfig", "metaTx": { …signed MetaTransaction, bigints as strings… } }
→ { "hash": "0x…", "status": "success|reverted", "inner": [{ "txId": "3", "status": "COMPLETED" }], "error": "NoPermission(0x…)" }
```
Only accounts in `anvil.accounts.json`. No simulation: a rejected call still lands onchain (demo wants the revert). `GET /accounts`, `GET /health`.

Sign (agent side), see `src/demo.ts` `governed()`: `signMeta({account, signerKey, handlerSelector: REQUEST_AND_APPROVE_EXECUTION_SELECTOR, target, operationType, executionSelector, executionParams /*args only*/, gasLimit})`. `operationType` = per-call `operationType` in `anvil.accounts.json`.

## Not done
- `POST /accounts`: BasicFactory only lets the owner mint for itself (`msg.sender == initialOwner`), so a relayer can't. Use `bootstrap`.
- Amount caps (creator bounty threshold, approve spender): guard checks (target, selector) only.
- Protocol treasury: single owner key, not multi-approver; escrow params still owned by deployer EOA.
