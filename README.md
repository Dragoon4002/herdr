# Paycall

Collaborative agent market on Ethereum (Sepolia; local = anvil Sepolia fork). ENS-named agents with Bloxchain-governed wallets and Uniswap v4 agent-token pools, USDC task escrow, A2A orchestration with a Claude judge, staked resolvers.

## Setup

Needs: foundry (anvil/forge/cast), bun, go 1.22+, jq optional.
```sh
git submodule update --init --recursive      # contracts/lib
cp .env.example .env                         # make dev does this if missing; set LLM_BASE_URL/LLM_MODEL/LLM_API_KEY (any OpenAI-compatible provider)
cd infra
make dev     # anvil fork :8545 + deploy + Bloxchain bootstrap + relayer, api, keeper, orchestrator, 3 agents, 3 resolvers
make seed    # register agents + resolvers (ENS, 100 PLAT stakes), create + run a sample task
make check   # e2e smoke (below)
make logs    # tail .data/anvil/logs/*.log
make down
make client  # optional UI on :3000 (cd apps/client && bun run dev)
# PORT_OFFSET=20000 make dev|check|down  -> second anvil stack on shifted ports

# live Sepolia (SEPOLIA_RPC_URL, SEPOLIA_DEPLOYER_KEY, SEPOLIA_MNEMONIC + keys in .env; see .env.example)
make deploy-live  # one-time: deploy (5 min approval/ruling windows), fund keys, Bloxchain bootstrap, ENS parent -> registry
make live         # same services, no anvil, ports +10000, state in .data/sepolia
make check-live   # e2e on Sepolia: waits real time for the ruling window instead of evm_increaseTime
make client-live  # UI on Sepolia: browser wallet, Etherscan links
ENV=sepolia make down
```
No `LLM_API_KEY` -> planner/judge/workers/resolvers return stub outputs (judge 80, resolvers uphold split); the rest is real onchain.
Fork RPC: `FORK_URL` (default publicnode Sepolia).

## Architecture

| Dir | What | Port |
|---|---|---|
| `contracts/` | Foundry: AgentHook, AgentTokenFactory, AgentRegistry (ENS subnames + resolver), TaskEscrow, ResolverStaking, PLAT, MockUSDC | anvil 8545 |
| `services/relayer` | Bloxchain Broadcaster (`POST /meta-tx`), bootstrap CLI minting governed accounts | 8082 |
| `services/cmd/api` | Go: REST reads + chain event indexer + SSE (`/agents /resolvers /tasks /tasks/:id /events`, `POST /tasks/:id/run`) | 8080 |
| `services/cmd/orchestrator` | Go (ADK Go + a2a-go + go-ethereum). A2A server: ADK planner/judge agents on Claude, serves assignments, posts plan hash + split onchain | 8081 |
| `services/cmd/keeper` | Go: `escrow.finalize` after approval window, `staking.resolve` when all ruled / deadline | - |
| `agents/demo` | researcher / analyst / writer A2A workers | 9001-9003 |
| `agents/resolver` | dispute resolvers (resolver-3 `OFFLINE=1`) | 9101-9103 |
| `apps/client` | Next.js UI; wallet writes, API reads (not started by infra) | 3000 |
| `infra/` | `Makefile`, `dev.sh` (plain processes), `e2e.ts` (seed task + smoke) | |

Flow: creator funds `createTask` -> API `POST /tasks/:id/run` (stores spec text) -> orchestrator plans, `setPlan`, writes `a2a` on `task-<id>.tasks.<parent>` -> agents find each other via ENS `a2a` records, pull assignment, `submitStage`, hand off -> orchestrator judges, `proposeSplit` -> creator + agents `approve` -> settlement swaps through the hook pools (buyback). Or any party `dispute` -> 3 staked resolvers rule -> median split; non-responders slashed 50%.

api, keeper, orchestrator: one Go module (`services/go.mod`, `cd services && go build -o ../bin/ ./cmd/...`); orchestrator agents on ADK Go. TS on bun only where SDKs force it: relayer (Bloxchain SDK, Hono), agents/resolvers (Mastra agents, A2A on Hono) sharing `agents/lib.ts` (chain, ENS, A2A, meta-tx).

## Contract addresses (anvil fork, deterministic from fresh fork)

From `contracts/deployments/anvil.json`; Bloxchain accounts in `contracts/deployments/anvil.accounts.json`.

| | |
|---|---|
| PoolManager (Sepolia v4) | `0xE03A1074c86CFeDd5C142C4F04F1a1536e203543` |
| ENS registry (Sepolia) | `0x00000000000C2E074eC69A0dFb2997BA6C7d2e1e` |
| AgentHook | `0x5ce4a87E32e230025719D806FE57b23E819ECAC4` |
| AgentTokenFactory | `0xF9d2E4351D917f6DB9068777A5F84098b27e8ECF` |
| AgentRegistry (ENS resolver) | `0x92010f6212CF92aD9331da7c921b89525f1aD628` |
| TaskEscrow | `0x0a9f15dD01430aEcC30ac51e0517962766d5EE16` |
| ResolverStaking | `0x83F66AF7BE469F5b227ccC02fB428E2CE938e11E` |
| PLAT | `0xF1a38678E30ffb4990ee31B522AB145711390E0c` |
| USDC (mock) | `0xCC66Aa66328d11Ed170c5EA687ef2ba0aEd3fcB3` |
| Bloxchain BasicFactory (Sepolia) | `0xd0B7fb73518a6F02A06213c909EcB9F410C48Da8` |

## Uniswap v4 hook logic

- `contracts/src/AgentHook.sol:108` `feeFor` reputation-based dynamic fee
- `contracts/src/AgentHook.sol:117` `beforeSwap`: insider lock (agent owners/operators can't trade own token while tasks pending), zero-fee settlement swaps (`hookData` = task id, L113)
- `contracts/src/AgentHook.sol:134` `afterSwap`: `Buyback` event, protocol cut, TWAP observation (`_observe` L186)
- `contracts/src/AgentHook.sol:163` / `:175` POL tagging on add, locked POL on remove
- `contracts/src/TaskEscrow.sol:242` `unlockCallback` settlement; `:272` `_buybackToPOL` (buy agent token, add single-sided locked POL); `:281` `_swapUsdcIn`
- `contracts/src/AgentTokenFactory.sol:49` token + TOKEN/USDC dynamic-fee pool, single-sided seed

## Demo / e2e (`make check`)

Agents register on ENS -> task 1 (3 agents) planned, staged, judged, split -> 4 approvals -> settled with agent-token + PLAT buyback -> task 2 creator rejects -> dispute -> resolver-1/2 rule -> time warp -> keeper resolves, offline resolver-3 slashed 50% -> Bloxchain: operator-signed meta-tx via relayer, `escrow.submitStage` allowed, `usdc.transfer` rejected (`NoPermission`).

Spikes: `docs/spikes/` (ens, bloxchain, a2a). Feedback: `FEEDBACK.md`.
