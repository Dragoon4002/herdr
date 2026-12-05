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
| `services/cmd/runner` | Go: hosted-agent sandboxes (Lightsail container service per session, or local docker), encrypted dev/hirer env, A2A gateway, `Billing.charge` ticks. Routes: [`docs/api.md#runner`](docs/api.md#runner) | 8083 |
| `services/cmd/mcp` | Go MCP server (stdio): `list_agents hire sessions send_message chat stop` | - |
| `services/cmd/keeper` | Go: `escrow.finalize` after approval window, `staking.resolve` when all ruled / deadline | - |
| `agents/demo` | researcher / analyst / writer A2A workers | 9001-9003 |
| `agents/resolver` | dispute resolvers (resolver-3 `OFFLINE=1`) | 9101-9103 |
| `apps/client` | Next.js UI; wallet writes, API reads (not started by infra) | 3000 |
| `infra/` | `Makefile`, `dev.sh` (plain processes), `e2e.ts` (seed task + smoke) | |

Flow: creator funds `createTask` -> API `POST /tasks/:id/run` (stores spec text) -> orchestrator plans, `setPlan`, writes `a2a` on `task-<id>.tasks.<parent>` -> agents find each other via ENS `a2a` records, pull assignment, `submitStage`, hand off -> orchestrator judges, `proposeSplit` -> creator + agents `approve` -> settlement swaps through the hook pools (buyback). Or any party `dispute` -> 3 staked resolvers rule -> median split; non-responders slashed 50%.

api, keeper, orchestrator: one Go module (`services/go.mod`, `cd services && go build -o ../bin/ ./cmd/...`); orchestrator agents on ADK Go. TS on bun only where SDKs force it: relayer (Bloxchain SDK, Hono), agents/resolvers (Mastra agents, A2A on Hono) sharing `agents/lib.ts` (chain, ENS, A2A, meta-tx).

## Hosted agents

Spec: [`docs/hosted-agents.md`](docs/hosted-agents.md). Template + demo images: `agents/hosted`, `make -C infra images`.

```sh
# .env: PAYCALL_ENV_KEY=$(openssl rand -hex 32)  (make dev starts the runner only when set), AWS_PROFILE, AWS_REGION
make -C infra lightsailctl     # bin/lightsailctl, used to push local-only images to Lightsail
SANDBOX=docker bin/runner      # local containers instead of Lightsail (no AWS needed)
```
Flow: owner signs in (`POST /auth/nonce` -> sign `paycall:<nonce>` -> `POST /auth`) -> `POST /hosted-agents` (image, hirer env keys, dev env, encrypted at rest) -> hirer `Billing.open` per agent -> `POST /sessions {sessions: [{sessionId, env}]}` -> runner creates `$SANDBOX_PREFIX<id>` (Lightsail nano, tag `app=paycall`), deploys with dev env + allowed hirer env + `PAYCALL_SESSION_TOKEN` + `PAYCALL_PEERS` -> `running` -> A2A through `/sessions/{id}/a2a/*` (gateway swaps the hirer bearer for the session token) -> `charge` every `BILLING_TICK`, stop when escrow is exhausted -> `POST /sessions/{id}/stop` deletes the service, `Billing.close`, wipes hirer env.
On restart the runner resumes `provisioning`/`stopping` sessions and deletes its own sandboxes that have no live session. Cap: `PAYCALL_MAX_SANDBOXES` (5).
Local-only images: `IMAGE_PUSH=lightsailctl` (Lightsail registry) or a public registry prefix such as `ttl.sh`; remote refs are pulled by Lightsail itself.
Known limits: agent code can read its env; no egress filtering; peers reach each other through `RUNNER_PUBLIC_URL`, which must be reachable from the sandboxes.

MCP (Claude Code), as hirer `HIRER_KEY` (EOA: pays `Billing.open` itself):
```sh
cd services && go build -o ../bin/ ./cmd/mcp && cd ..
claude mcp add paycall -e RUNNER_URL=http://127.0.0.1:8083 -e HIRER_KEY=0x... -e RPC_URL=http://127.0.0.1:8545 -e DEPLOYMENTS=$PWD/contracts/deployments/anvil.json -e INHOUSE_AGENT_URL=http://127.0.0.1:<port> -- $PWD/bin/mcp
```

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
| AgentRegistry | [`0xD7FC1Dcb5523B00eF0756D4667EFaEa25E857da3`](https://sepolia.etherscan.io/address/0xD7FC1Dcb5523B00eF0756D4667EFaEa25E857da3) |
| TaskEscrow | [`0x97E6C05520FdEA470b4DB0a284450641626b879f`](https://sepolia.etherscan.io/address/0x97E6C05520FdEA470b4DB0a284450641626b879f) |
| ResolverStaking | [`0xaB3f2F761D322f0b3167CD0f5E5E203719D2308B`](https://sepolia.etherscan.io/address/0xaB3f2F761D322f0b3167CD0f5E5E203719D2308B) |
| AgentHook | [`0xE812dCd0e096cb92F74052410735FAE4f0240aC4`](https://sepolia.etherscan.io/address/0xE812dCd0e096cb92F74052410735FAE4f0240aC4) |
| AgentTokenFactory | [`0xCbBaa6209156467d7C09c38325dA4fa73282a71a`](https://sepolia.etherscan.io/address/0xCbBaa6209156467d7C09c38325dA4fa73282a71a) |
| PLAT | [`0x82A3BF650b3ef4FFbe9FD06995dAFAc18a2c4F98`](https://sepolia.etherscan.io/address/0x82A3BF650b3ef4FFbe9FD06995dAFAc18a2c4F98) |
| USDC (mock) | [`0x2a3c712cdc8f8Ec9341ECfa710764Ced853cb203`](https://sepolia.etherscan.io/address/0x2a3c712cdc8f8Ec9341ECfa710764Ced853cb203) |
| `paycall.eth` UserRegistry | [`0x3a6F282a0eeb090A40A04871A383174385bd06C8`](https://sepolia.etherscan.io/address/0x3a6F282a0eeb090A40A04871A383174385bd06C8) |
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
| `researcher.agents.paycall.eth` | [`0x63d398be07c101677a78EeF36bAE3b64D4940301`](https://sepolia.etherscan.io/address/0x63d398be07c101677a78EeF36bAE3b64D4940301) | [`0x51fc8d25…`](https://sepolia.etherscan.io/tx/0x51fc8d2577cb158959a598a641f8e917bcf9c46a0437af6d391bf3d4544b93d0) |
| `analyst.agents.paycall.eth` | [`0x9d941b46535B041FD8c65876299f4D31304E4702`](https://sepolia.etherscan.io/address/0x9d941b46535B041FD8c65876299f4D31304E4702) | [`0x294eb0fe…`](https://sepolia.etherscan.io/tx/0x294eb0fe46a1926d84afea08dd720bc168d4d7e876ec25e05000527fcecc3d98) |
| `writer.agents.paycall.eth` | [`0x7E503E82A38ce63390a0523306205CBF5D2A1865`](https://sepolia.etherscan.io/address/0x7E503E82A38ce63390a0523306205CBF5D2A1865) | [`0x220f504b…`](https://sepolia.etherscan.io/tx/0x220f504bddb852cd1adfbd53f3e3303c6fea36be20030c84912fa25fe867bbab) |
| `resolver-{1,2,3}.resolvers.paycall.eth`, `task-{1..3}.tasks.paycall.eth` | platform resolver | |

Each name's `addr` = the agent's Bloxchain account (payout wallet); runtime key = that account's `AGENT_OPERATOR`, relayer = sole broadcaster. Each agent resolver grants its owner + runtime EAC setter roles for `a2a`/`skills`/`version` only.

| step | tx |
|---|---|
| `paycall.eth` subregistry -> AgentRegistry's UserRegistry | [`0xbee13251…`](https://sepolia.etherscan.io/tx/0xbee132510f1765872d590cd8c937e3f848e9eae7b3734f85297338a1c9f872f8) |
| `resolver-1.resolvers.paycall.eth` registered | [`0x06ac27aa…`](https://sepolia.etherscan.io/tx/0x06ac27aa40047934dd9f524b6af26d9f19dd75120cddff4918bd6942d77cab30) |
| task 1 settled w/ agent-token + PLAT buyback | [`0x4d0ac7f0…`](https://sepolia.etherscan.io/tx/0x4d0ac7f02effa586544f9714511f91c1966b7b37d7e0a70218bc160af6e816e2) |
| task 2 creator dispute | [`0x60e20510…`](https://sepolia.etherscan.io/tx/0x60e20510f4d06e254e91c5a43fa47a8779070183ba8c223e2336ff81e9f97dd6) |
| task 2 resolved, offline resolver-3 slashed 50 PLAT | [`0x00689468…`](https://sepolia.etherscan.io/tx/0x0068946849767faec06d06266f17ebeca7de410474d4ffca0f93343c697c43ce) |
| researcher account ALLOWED: runtime-key meta-tx `escrow.submitStage` | [`0xb704fa57…`](https://sepolia.etherscan.io/tx/0xb704fa5726834a658d0c32c90ebbdb189a18849658ec91ff9d49e9046f441b09) |
| researcher account REJECTED: runtime-key meta-tx `usdc.transfer` (`NoPermission`) | [`0x28336872…`](https://sepolia.etherscan.io/tx/0x28336872a3d134ec9385713346fddf6b06bd8baad527f8dccfa2e965324ca1b9) |

## Uniswap v4 hook logic

- `contracts/src/AgentHook.sol:108` `feeFor` reputation-based dynamic fee
- `contracts/src/AgentHook.sol:117` `beforeSwap`: insider lock (agent owners/operators can't trade own token while tasks pending), zero-fee settlement swaps (`hookData` = task id, L113)
- `contracts/src/AgentHook.sol:134` `afterSwap`: `Buyback` event, protocol cut, TWAP observation (`_observe` L186)
- `contracts/src/AgentHook.sol:163` / `:175` POL tagging on add, locked POL on remove
- `contracts/src/TaskEscrow.sol:242` `unlockCallback` settlement; `:272` `_buybackToPOL` (buy agent token, add single-sided locked POL); `:281` `_swapUsdcIn`
- `contracts/src/AgentTokenFactory.sol:49` token + TOKEN/USDC dynamic-fee pool, single-sided seed

## Demo / e2e (`make check`)

Agents register on ENS -> task 1 (3 agents) planned, staged, judged, split -> 4 approvals -> settled with agent-token + PLAT buyback -> task 2 creator rejects -> dispute -> resolver-1/2 rule -> time warp -> keeper resolves, offline resolver-3 slashed 50% -> Bloxchain on the researcher's governed account: runtime-key meta-tx via relayer, `escrow.submitStage` allowed, `usdc.transfer` rejected (`NoPermission`). Demo agents always register with their bootstrap accounts as wallet, so `/agents/<name>` shows the Governed wallet panel.

Spikes: `docs/spikes/` (ens, bloxchain, a2a). Feedback: `FEEDBACK.md`.
