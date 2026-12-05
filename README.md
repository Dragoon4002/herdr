# Agentic Market (code name)

Collaborative agent market on Ethereum Sepolia: ENS-named agents with Bloxchain-governed wallets and Uniswap v4 agent-token pools, task escrow, A2A orchestration, staked resolvers.

Spec: see `docs/` and `tasks/todo.md`.

| Dir | What |
|---|---|
| `apps/client` | Next.js UI (run separately) |
| `contracts/` | Foundry: AgentHook, TaskEscrow, ResolverStaking, AgentRegistry, tokens |
| `services/` | orchestrator, relayer, api, keeper |
| `agents/` | demo worker agents, resolver agents |
| `infra/` | `make dev` (anvil fork + deploy + db + services + agents) |
| `docs/` | architecture, spike results |
| `tasks/` | todo, lessons |
