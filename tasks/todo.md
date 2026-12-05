# Todo

## Day-1 spikes (plan §7) — results in docs/spikes/
- [x] ENSv2 + Enhanced Access Control on Sepolia (else custom AgentResolver)
- [x] Bloxchain cloneBlox on anvil fork, custom role, meta-tx via relayer, allowed + rejected call
- [x] v4 hook mined + deployed vs Sepolia PoolManager, dynamic fee pool, swap w/ hookData
- [x] A2A round-trip between two agents (TS @a2a-js/sdk; docs/spikes/a2a.md)

## Build
- [x] contracts: PlatformToken, AgentTokenFactory, AgentHook, AgentRegistry, TaskEscrow, ResolverStaking
- [x] services: relayer (TS/Hono, Bloxchain SDK); api+indexer, keeper, orchestrator (Go, one module, orchestrator on ADK Go)
- [x] agents: 3 demo workers, 3 resolvers (1 offline)
- [x] infra: make dev / seed / check (plain processes, anvil fork)
- [x] apps/client
- [x] README hook line refs; [ ] FEEDBACK.md content (skeleton only)
- [ ] ponytail review + fixes

## Integration (main)
- [x] merge contracts, relayer, agents, client (backend branch empty -> api+keeper written in integration)
- [x] make check e2e green on anvil fork (stub LLM)
- [ ] run with real LLM (LLM_API_KEY, Groq qwen)
- [x] demo agents act via Bloxchain accounts (wallet + AGENT_OPERATOR runtime key)
- [ ] resolvers act via Bloxchain accounts by default (RESOLVER_ACCOUNT_<i>; now EOA path)
- [ ] client browser pass vs live stack

## Go consolidation (2026-12-05)
- [x] merge feat/ts-hono-cleanup, feat/go-api-keeper, feat/go-orchestrator (--no-ff)
- [x] one Go module: services/cmd/{api,keeper,orchestrator}
- [x] dev.sh builds bin/ once, runs Go binaries
- [x] drop dead TS: lib.ts express shim, claude(), TASK_STATES, @anthropic-ai/sdk
- [x] repo-wide comment trim (Go, TS, sol, client, infra)
- [x] verify: go vet/test, tsc agents+relayer, client build+lint, forge build+test, make check 10/10

### Review
All green. Hook address moved (comment edit -> bytecode metadata), deployments JSON committed.

## Live Sepolia (feat/sepolia)
- [x] contracts: approval/ruling windows via constructor (env at deploy), registry.setWriter (orchestrator != deployer)
- [x] Deploy.s.sol: DEPLOY_NAME json, MNEMONIC for test-token mints, ENS init only if parent owned
- [x] getLogs chunked to 10 blocks (Alchemy free tier): api indexer, resolver poll
- [x] MNEMONIC env everywhere (anvil default); bloxchain clone gas from catalog on Sepolia
- [x] infra: ENV=sepolia (SEPOLIA_* -> unprefixed), PORT_OFFSET, make deploy-live / live / check-live; e2e waits real time on live
- [x] client: NEXT_PUBLIC_CHAIN=sepolia, injected only, explorer links
- [x] keys: fresh mnemonic, fund minimal ETH
- [x] deploy + bloxchain bootstrap on Sepolia, commit sepolia.json + sepolia.accounts.json
- [x] ENS: paycall.eth is ENSv2 -> setSubregistry(token, registry-owned UserRegistry); per-agent PermissionedResolver w/ EAC; UR reads
- [x] make check (anvil) + make check-live (Groq) green; README live section

### Review
- check (anvil, PORT_OFFSET=20000) 10/10, check-live (Sepolia, Groq) 10/10. forge 8/8.
- Sepolia gas quirks: creates ~5x local sim -> `--skip-simulation`; cloneBlox ~77M gas; receipts need 600s timeout.
- Spend: deployer -0.0501 ETH (0.05 parked in 10 funded EOAs, ~0.0013 burned). Deployer left 0.4499.
- Not done: Etherscan verify (no ETHERSCAN_API_KEY); ENS app subname display unchecked (no browser); `cast resolve-name` legacy-only.

## Hosted agents (2026-12-05) — spec docs/hosted-agents.md
- [ ] contracts: Billing.sol + registry pricePerHour + ENS image/price.hour/env.hirer records; Bloxchain hirer allowlist (wave 1)
- [ ] agents/hosted template + demo images, `make images` (wave 1)
- [ ] runner (Go): Lightsail lifecycle, encrypted envs, A2A gateway, billing ticks, Postgres sessions; MCP server (wave 1)
- [ ] apps/client: register hosted agent, marketplace, hire (multi), chat, stop+pay (wave 2)
- [ ] in-house Paycall Assistant agent (chat without hire; marketplace search/recommend) (wave 1b)
- [ ] e2e: register image → hire 2 agents on Lightsail → chat → stop → paid on anvil (wave 2)
