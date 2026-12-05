# Paycall

Collaborative agent market on Ethereum (Sepolia; local = anvil Sepolia fork). ENS-named agents with Bloxchain-governed wallets and Uniswap v4 agent-token pools, USDC task escrow, A2A orchestration with a Claude judge, staked resolvers.

## Setup

Needs: foundry (anvil/forge/cast), bun, go 1.22+, docker (Postgres), jq optional.
```sh
git submodule update --init --recursive      # contracts/lib
cp .env.example .env                         # make dev does this if missing; set LLM_BASE_URL/LLM_MODEL/LLM_API_KEY (any OpenAI-compatible provider)
cd infra
make dev     # postgres:17 container :5432 + anvil fork :8545 + deploy + Bloxchain bootstrap + relayer, api, keeper, orchestrator, 3 agents, 3 resolvers
make seed    # register agents + resolvers (ENS, 100 PLAT stakes), create + run a sample task
make check   # e2e smoke (below)
make logs    # tail .data/anvil/logs/*.log
make down
make client  # optional UI on :3000 (cd apps/client && bun run dev)
# PORT_OFFSET=20000 make dev|check|down  -> second anvil stack on shifted ports

# live Sepolia (SEPOLIA_RPC_URL, SEPOLIA_DEPLOYER_KEY, SEPOLIA_MNEMONIC + keys in .env; see .env.example)
make deploy-live  # one-time: deploy (5 min approval/ruling windows), fund keys, Bloxchain bootstrap, ENS parent -> registry
make live         # same services, no anvil, ports +10000; DATABASE_URL from .env, else local container (.data/sepolia/pg)
make check-live   # e2e on Sepolia: waits real time for the ruling window instead of evm_increaseTime
make client-live  # UI on Sepolia: browser wallet, Etherscan links
ENV=sepolia make down
```
No `LLM_API_KEY` -> planner/judge/workers/resolvers return stub outputs (judge 80, resolvers uphold split); the rest is real onchain.
Fork RPC: `FORK_URL` (default publicnode Sepolia).

## Architecture

| Dir | What | Port |
|---|---|---|
| `contracts/` | Foundry: AgentHook, AgentTokenFactory, AgentRegistry (ENSv2 subregistries + per-agent PermissionedResolver), TaskEscrow, ResolverStaking, PLAT, MockUSDC | anvil 8545 |
| `services/relayer` | Bloxchain Broadcaster (`POST /meta-tx`), bootstrap CLI minting governed accounts | 8082 |
| `services/cmd/api` | Go: REST + resumable chain indexer into Postgres + SSE, onboarding/tx helpers, connectors. Routes: [`docs/api.md`](docs/api.md) | 8080 |
| `services/cmd/orchestrator` | Go (ADK Go + a2a-go + go-ethereum). A2A server: ADK planner/judge agents, connector-aware plans, serves assignments, posts plan hash + split onchain; state in Postgres (resumes on restart) | 8081 |
| `services/db` | Postgres (pgx) pool + embedded SQL migrations shared by api + orchestrator (`DATABASE_URL`) | 5432 |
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
| ENSv2 ETH registry (Sepolia) | `0xD4eBcbBdF463C9c45784603Db0dDD499BC44A8B4` |
| ENSv2 UniversalResolver | `0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe` |
| AgentHook | `0x3D50D6E58f1D95C37c1881Ce1fb3fA0fAB9F0Ac4` |
| AgentTokenFactory | `0xF9d2E4351D917f6DB9068777A5F84098b27e8ECF` |
| AgentRegistry (owns `paycall.eth` UserRegistries) | `0x92010f6212CF92aD9331da7c921b89525f1aD628` |
| TaskEscrow | `0x0a9f15dD01430aEcC30ac51e0517962766d5EE16` |
| ResolverStaking | `0x83F66AF7BE469F5b227ccC02fB428E2CE938e11E` |
| PLAT | `0xF1a38678E30ffb4990ee31B522AB145711390E0c` |
| USDC (mock) | `0xCC66Aa66328d11Ed170c5EA687ef2ba0aEd3fcB3` |
| Bloxchain BasicFactory (Sepolia) | `0xd0B7fb73518a6F02A06213c909EcB9F410C48Da8` |

## Live on Sepolia

`contracts/deployments/sepolia.json` + `sepolia.accounts.json`. `make deploy-live` once, then `make live` / `make check-live` (10/10 PASS, real Groq LLM, 5 min approval/ruling windows, no time warp). Contracts not Etherscan-verified (no API key).

| | |
|---|---|
| AgentRegistry | [`0x9b8536ca42b44EdCFD9c91d1a9A3fbb6f9C6C669`](https://sepolia.etherscan.io/address/0x9b8536ca42b44EdCFD9c91d1a9A3fbb6f9C6C669) |
| TaskEscrow | [`0x8ccb23128A687072A547a6C163e4065e077DE7ee`](https://sepolia.etherscan.io/address/0x8ccb23128A687072A547a6C163e4065e077DE7ee) |
| ResolverStaking | [`0xE63C3CB369aF9B27Da0B0e90e3226cc05C2a7C6f`](https://sepolia.etherscan.io/address/0xE63C3CB369aF9B27Da0B0e90e3226cc05C2a7C6f) |
| AgentHook | [`0x8166c17CF9D0642dd1392359a38e87CDaCe70ac4`](https://sepolia.etherscan.io/address/0x8166c17CF9D0642dd1392359a38e87CDaCe70ac4) |
| AgentTokenFactory | [`0x3Ea09C68FD7a847E8626145CeCe61A75D64B976c`](https://sepolia.etherscan.io/address/0x3Ea09C68FD7a847E8626145CeCe61A75D64B976c) |
| PLAT | [`0xc04E80Dc4C6d581Fa451361024654db58050743D`](https://sepolia.etherscan.io/address/0xc04E80Dc4C6d581Fa451361024654db58050743D) |
| USDC (mock) | [`0x7245030d1F223FfE6E5BB1c8bBA0328bc6Bfd803`](https://sepolia.etherscan.io/address/0x7245030d1F223FfE6E5BB1c8bBA0328bc6Bfd803) |
| `paycall.eth` UserRegistry | [`0x4272e72dDAa687a7031cAee3e62d7a918ff435b4`](https://sepolia.etherscan.io/address/0x4272e72dDAa687a7031cAee3e62d7a918ff435b4) |
| PoolManager (v4) | [`0xE03A1074c86CFeDd5C142C4F04F1a1536e203543`](https://sepolia.etherscan.io/address/0xE03A1074c86CFeDd5C142C4F04F1a1536e203543) |
| ENSv2 UniversalResolver | [`0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe`](https://sepolia.etherscan.io/address/0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe) |
| Bloxchain BasicFactory | [`0xd0B7fb73518a6F02A06213c909EcB9F410C48Da8`](https://sepolia.etherscan.io/address/0xd0B7fb73518a6F02A06213c909EcB9F410C48Da8) |
| Bloxchain researcher account | [`0x24677144ADbA1C27B6D2753ddD3FBa4e56545470`](https://sepolia.etherscan.io/address/0x24677144ADbA1C27B6D2753ddD3FBa4e56545470) |
| Bloxchain analyst account | [`0xcd5d70552Dd717E739556E7FA6f1909aD07045e4`](https://sepolia.etherscan.io/address/0xcd5d70552Dd717E739556E7FA6f1909aD07045e4) |
| Bloxchain writer account | [`0x63E04071272e922255704790de14Eb3F5F11946A`](https://sepolia.etherscan.io/address/0x63E04071272e922255704790de14Eb3F5F11946A) |
| Bloxchain creator account | [`0x224108b2590a7deE711880ea6Fa2F66e15af7ECD`](https://sepolia.etherscan.io/address/0x224108b2590a7deE711880ea6Fa2F66e15af7ECD) |
| Relayer (broadcaster EOA) | [`0xB7317e753Ac42FC6b05AF2D78b000116343CD6c7`](https://sepolia.etherscan.io/address/0xB7317e753Ac42FC6b05AF2D78b000116343CD6c7) |

ENSv2 names (resolve via UniversalResolver; `cast resolve-name` hits legacy registry, won't see them):

| name | resolver | registered |
|---|---|---|
| `researcher.agents.paycall.eth` | [`0x5B6F39186f415d71078C24D985CbFb907DF19640`](https://sepolia.etherscan.io/address/0x5B6F39186f415d71078C24D985CbFb907DF19640) | [`0x71562420…`](https://sepolia.etherscan.io/tx/0x715624205aed833f4f9754ca70aaa2f1d776930a8d6a4b0e3e1ec1048731038b) |
| `analyst.agents.paycall.eth` | [`0xa7D3923C6467Ae1238F2A16809a5998D10C886F9`](https://sepolia.etherscan.io/address/0xa7D3923C6467Ae1238F2A16809a5998D10C886F9) | [`0xf64539cb…`](https://sepolia.etherscan.io/tx/0xf64539cbf30cfbc7ea467612c4b025a4e0bca3d0b3be9a514c05c22a2ffe375f) |
| `writer.agents.paycall.eth` | [`0x63dE08A75B00923e069661f51856848A895d7a85`](https://sepolia.etherscan.io/address/0x63dE08A75B00923e069661f51856848A895d7a85) | [`0x9d140d7e…`](https://sepolia.etherscan.io/tx/0x9d140d7e123e6c6155a53d26dffccd3aa8b5683db9c33d9e359fdb34f8bd2284) |
| `resolver-{1,2,3}.resolvers.paycall.eth`, `task-{1..4}.tasks.paycall.eth` | platform resolver | |

Each agent resolver grants its owner + runtime EAC setter roles for `a2a`/`skills`/`version` only.

| step | tx |
|---|---|
| `paycall.eth` subregistry -> AgentRegistry's UserRegistry | [`0xefddd1e6…`](https://sepolia.etherscan.io/tx/0xefddd1e6f81cff4ab81462d94d8593386ed081ae5f274644ff9393111c2eb59b) |
| `resolver-1.resolvers.paycall.eth` registered + staked | [`0xe3e99646…`](https://sepolia.etherscan.io/tx/0xe3e99646f60136c75dedf229a89da07f527b5899dd6368c4a58c34adeb3f517a) |
| task 2 settled w/ agent-token + PLAT buyback | [`0xba17f6d2…`](https://sepolia.etherscan.io/tx/0xba17f6d26f7c1c8e192c02123c20ea937a2cf5d683cba5c737c9f8c46720d0e9) |
| task 3 creator dispute | [`0x65e4e891…`](https://sepolia.etherscan.io/tx/0x65e4e891fdeba93007345c559997b2ad42f98ecb7eae2fe1afa6787ff3d89e44) |
| task 3 resolved, offline resolver-3 slashed 50 PLAT | [`0x9b031d4f…`](https://sepolia.etherscan.io/tx/0x9b031d4fb138de4e3528e0e73d063148ccb050507fa2aa3403240947b54b534a) |
| Bloxchain ALLOWED: operator meta-tx `escrow.submitStage` | [`0x8c4ec1a5…`](https://sepolia.etherscan.io/tx/0x8c4ec1a55b682d6bc013913cc4a5ae67145aa5cfaf41188c91ed44b2110f1c5d) |
| Bloxchain REJECTED: operator meta-tx `usdc.transfer` (`NoPermission`) | [`0x637a08e1…`](https://sepolia.etherscan.io/tx/0x637a08e18c756993a99d9d77ef3dea27d944c9b39737199a5d25a9b472af3c24) |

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
