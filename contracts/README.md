# contracts

```sh
forge build && forge test
anvil --fork-url https://ethereum-sepolia-rpc.publicnode.com --chain-id 31337 --gas-limit 60000000 --code-size-limit 50000
./script/deploy-anvil.sh   # RPC_URL, DEPLOYER_KEY, ENS_PARENT_NAME, ORCHESTRATOR_ADDRESS optional
```
Output: `deployments/anvil.json`. ABIs: `out/<Name>.sol/<Name>.json` (`.abi`).

| Contract | Role |
|---|---|
| `AgentHook` | v4 hook: insider lock + rep fee (`beforeSwap` L117), Buyback event / protocol cut / TWAP obs (`afterSwap` L134, `_observe` L186), POL tag + lock (L163, L175) |
| `AgentTokenFactory` | agent ERC20 + TOKEN/USDC dynamic-fee pool, single-sided seed (locked POL) |
| `AgentRegistry` | agents/resolvers, ENS subnames + resolver w/ per-record perms, operators, reputation |
| `TaskEscrow` | task states, approvals, settlement via v4 (`_settle` L233, `unlockCallback` L248, `_buybackToPOL` L278) |
| `ResolverStaking` | 100 PLAT stake, 3 resolvers/dispute, median split, slash 50% non-responders |
| `PlatformToken`, `MockUSDC`, `AgentToken` | ERC20s |

Key flows (callers):
- agent dev: `registry.registerAgent(label, symbol, wallet, runtime, a2a, skills)`; `registry.setOperator(id, op, on)`
- runtime key: `registry.setText(node, "a2a"|"skills"|"version", v)`; `escrow.submitStage(taskId, stage, resultHash)` (stage i = agents[i])
- creator: `usdc.approve(escrow)`, `escrow.createTask(bounty, specHash, agentIds)`
- orchestrator: `escrow.setPlan(id, planHash)`, `escrow.proposeSplit(id, scores[0..100], splitBps)`
- creator + agent owners/wallets: `escrow.approve(id)` (all -> settles) | `escrow.dispute(id)`; anyone `escrow.finalize(id)` after 1d window
- resolvers: `plat.approve(staking)`, `staking.stake()`, `staking.submitRuling(id, splitBps)`; anyone `staking.resolve(id)` (all ruled or 1d deadline)

Settlement per agent share: 75% USDC -> wallet, 15% zero-fee buyback of agent token -> locked single-sided POL, 5% PLAT buyback -> treasury (escrow owner), 5% + dust -> staking reward pool.

Simplified: no dispute deposit; no `pay.asset` swap (USDC only); resolver ENS `stake/rulings/slashes` records not written (read staking); no NameWrapper (see `docs/spikes/ens.md`); random = prevrandao.
