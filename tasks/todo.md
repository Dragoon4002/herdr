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
- [ ] agents/resolvers act via Bloxchain accounts (AGENT_ACCOUNT + operator key); now EOA path, Bloxchain shown by relayer demo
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
