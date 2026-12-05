# agents

TS/bun (A2A JS SDK v1.0 + `@bloxchain/sdk` both TS). Workers/resolvers are Mastra agents (`@mastra/core`, any OpenAI-compatible provider via `@ai-sdk/openai-compatible`); A2A served by Hono (Mastra's A2A server uses other paths, so we keep ours). Orchestrator is Go (`services/cmd/orchestrator`, ADK Go).

```sh
cd agents && bun install
bun agents/roundtrip.ts                 # A2A round-trip check, no chain needed
# needs: anvil fork + contracts/script/deploy-anvil.sh + forge build (ABIs from contracts/out)
cd infra && make dev                    # whole stack: orchestrator :8081, agents :9001-9003, resolvers :9101-9103 (3 OFFLINE)
curl localhost:8081/run -H 'content-type: application/json' -d '{"taskId":1,"spec":"<spec text>"}'
```
No `LLM_API_KEY` -> deterministic stub LLM outputs (flow still runs end to end).

| File | What |
|---|---|
| `lib.ts` | chain clients + Foundry ABIs, ENS live lookup (ENSRegistry.resolver -> text), A2A serve/send, Mastra model, `relay()` meta-tx |
| `seed.ts` | idempotent: register 3 agents + 3 resolvers (ENS names, a2a records), resolvers stake 100 PLAT |
| `demo/agent.ts` | `ROLE=researcher\|analyst\|writer` worker; tools `fetch_url`, `submit_stage` |
| `resolver/resolver.ts` | `INDEX=1..3`, `OFFLINE=1` never rules (slashed); tools `read_evidence`, `submit_ruling` |
| `../services/cmd/orchestrator` | Go/ADK: planner, assignments, judge, `setPlan`/`proposeSplit` |

## Flow
1. `POST /run {taskId, spec}` (must hash to onchain `spec`; API `POST /tasks/:id/run` forwards it). Claude plans 1 stage per agent (stage i = `agents[i]`), `setPlan(planHash)`, writes orchestrator card URL to `task-<id>.tasks.<parent>` `a2a`, sends `task_ready` to stage-0 agent (resolved via its ENS `a2a`).
2. Agent: resolves orchestrator via task ENS `a2a` (fallback `ORCHESTRATOR_URL`) -> `get_assignment` -> Claude -> `escrow.submitStage(hash)` via `relay()` -> `submit` (full text) -> `handoff` to `next` agent via its ENS `a2a`.
3. Orchestrator checks onchain hash, scores with Claude judge (0-100), when all delivered `proposeSplit(scores, bps ∝ scores)`.
4. Dispute: resolvers poll `DisputeOpened`, pull `get_evidence` over A2A, Claude rules split, `staking.submitRuling` via `relay()`. Keeper/anyone calls `staking.resolve`.

Orchestrator also: `GET /tasks/:id` (plan, stage outputs, scores, rationales, split, txs). State persisted in Postgres (`DATABASE_URL`, shared with the API).

## A2A messages (one DataPart each way, JSON-RPC binding, card at `/.well-known/agent-card.json`)
| To | Data | Reply |
|---|---|---|
| orchestrator | `{type:"get_assignment", taskId, agent:<ens name>}` | `{stage, spec, title, instructions, next}` |
| orchestrator | `{type:"submit", taskId, stage, result, tx}` | `{ok}` |
| orchestrator | `{type:"get_evidence", taskId}` | task + onchain state |
| agent | `{type:"task_ready", taskId}` / `{type:"handoff", taskId, from, output}` | `{ok}` (work runs async) |
| resolver | `{type:"status"}` | stake, offline |

## Meta-tx contract with relayer
Demo agents always act through their governed account from `ACCOUNTS_FILE` (relayer bootstrap): wallet = that account, runtime key = its `AGENT_OPERATOR` (`AGENT_ACCOUNT`/`AGENT_KEY` override). With an account (or `RESOLVER_ACCOUNT`) and `RELAYER_URL` set, `relay()` builds a Bloxchain `requestAndApproveExecution` meta-tx (`SIGN_META_REQUEST_AND_APPROVE`, operationType read from the account's function schema for the selector, `executionParams` = ABI args without selector), signs EIP-712 with the runtime key and `POST $RELAYER_URL/meta-tx {account, metaTx}` (bigints as strings), expects `{hash, status, inner}` with an inner `COMPLETED`. Relayer bootstrap must: grant runtime key a role with that action on `submitStage`/`submitRuling`/`approve`/`stake` selectors, whitelist escrow/staking/PLAT targets. Otherwise direct tx from runtime key (it is a registered operator).
