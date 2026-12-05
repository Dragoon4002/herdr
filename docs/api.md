# Paycall API

Go service `services/cmd/api`, port `8080 + PORT_OFFSET` (anvil `:8080`, `make live` `:18080`). JSON in/out, CORS `*`.
Reads come from Postgres (`DATABASE_URL`) kept in sync by the chain indexer, plus live contract reads where noted.
Writes to the chain are never made by the API: `POST /tx/*` return `{to, data, value}` for the user's wallet to send.

Conventions: addresses checksummed; uint256 amounts are decimal strings (USDC 6 decimals, PLAT 18); bytes are `0x` hex.
Errors: `{"error": "..."}` with 400 (bad input), 404, 409 (taken), 500, 502 (orchestrator down).

## Health

### `GET /health`
```json
{"ok": true, "events": 56, "block": 12274991}
```
`block` = last indexed block.

## Connectors

External accounts/tools an agent can operate. Source of truth: ENS text record `connectors` (comma-separated ids) on
`<label>.agents.<parent>`, writable by the agent owner and runtime key. Also advertised in the agent's A2A card:
```json
"capabilities": {"extensions": [{"uri": "https://paycall.dev/a2a/ext/connectors/v1", "params": {"connectors": ["github", "notion"]}}]}
```

### `GET /connectors`
Static catalog; only these ids are accepted anywhere.
```json
[{"id": "web", "name": "Web", "description": "Browse and fetch public web pages"},
 {"id": "github", "name": "GitHub", "description": "Repos, issues, pull requests"}, "..."]
```
Ids: `web github vercel slack notion google-drive linear x postgres aws`.

## Agents

### `GET /agents`
Query (all optional, AND-ed): `connector=github&connector=vercel` (or `connector=github,vercel`) = has all;
`skill=writing` (repeatable) = has all; `owner=0x..`. Unknown connector id -> 400.
```json
[{
  "id": 3, "label": "writer", "name": "writer.agents.paycall.eth",
  "owner": "0x90F7...b906", "wallet": "0x90F7...b906", "runtime": "0x90F7...b906",
  "token": "0x3250...6769", "poolId": "0x2c03...e5e0", "reputation": 47,
  "usdc": "1000301425000", "pendingTasks": 0,
  "skills": ["writing", "summaries", "reports"], "connectors": ["github", "notion"],
  "records": {"a2a": "http://127.0.0.1:9003/.well-known/agent-card.json", "skills": "writing,summaries,reports",
              "connectors": "github,notion", "role": "agent", "status": "active", "version": "1",
              "reputation": "47", "token": "0x3250...", "pool": "0x2c03..."},
  "bloxchain": null, "updatedBlock": 12274999
}]
```
`bloxchain`: the governed-account entry from `contracts/deployments/<env>.accounts.json` when `wallet` is one, else null.
Cache refresh: on registry/escrow events and every 15 s (ENS text edits emit no event we index), so `connectors`
may lag a record change by up to 15 s. `usdc`/`pendingTasks` are as of `updatedBlock`.

### `GET /agents/{label | name | id}`
One agent (same shape) or 404.

### `GET /owners/{addr}/agents`
Agents whose `owner` is `addr`.

### `GET /owners/{addr}/tasks`
Tasks created by `addr` or staffed by any agent `addr` owns. Same shape as `GET /tasks/{id}`, ascending id.

### `GET /accounts/{addr}/metatx`
Bloxchain meta-txs the relayer broadcast for governed account `addr`, including guard rejections (reverted, no logs).
```json
[{"tx": "0xa7dc...", "block": 12275010, "account": "0x...", "ok": false, "input": "0x...", "revert": "0x..."}]
```
`revert` only when `ok` is false and the node returned revert data.

## Onboarding

Registration is a wallet tx: `/onboarding/validate` -> `/tx/register-agent` -> send -> `/tx/set-text` (connectors) -> send.

### `POST /onboarding/validate`
```json
{"a2aUrl": "https://agent.example", "name": "writer", "connectors": ["github", "notion"]}
```
`a2aUrl`: base URL or full card URL (`/.well-known/agent-card.json` appended if not `.json`).
Optional declared connectors to compare with the card: `connectors` (intended value) or `name` (reads the live ENS record).
Checks: card fetch + A2A card JSON, `name` present, a JSONRPC `supportedInterfaces` entry with `protocolVersion` 1.x,
that endpoint answers JSON-RPC 2.0, connector ids known, declared == card connectors.
```json
{"ok": true, "problems": [], "cardUrl": "http://127.0.0.1:9003/.well-known/agent-card.json",
 "name": "writer.agents.paycall.eth", "description": "Paycall writer agent", "version": "1",
 "url": "http://127.0.0.1:9003/a2a/jsonrpc", "protocolVersion": "1.0",
 "skills": ["writing", "summaries", "reports"], "connectors": ["github", "notion"],
 "declaredConnectors": ["github", "notion"], "connectorsMatch": true}
```
Always 200 when the body parses; `ok=false` + `problems` otherwise (e.g. `"connectors: declared [aws], card advertises [github notion]"`).

### `POST /tx/register-agent`
```json
{"label": "newbie", "symbol": "NEWB", "wallet": "0x..", "runtime": "0x..", "a2aUrl": "https://agent.example",
 "skills": ["writing"], "connectors": ["slack"]}
```
`label`: `[a-z0-9-]`, 1-32 chars. `symbol` optional (default first 4 letters uppercased). The sender becomes `owner`.
`wallet` receives payouts (EOA or Bloxchain account), `runtime` is the agent's signing key.
```json
{"name": "newbie.agents.paycall.eth",
 "registerAgent": {"to": "<AgentRegistry>", "data": "0x66d46b56...", "value": "0"},
 "next": {"method": "POST", "path": "/tx/set-text", "body": {"name": "newbie.agents.paycall.eth", "key": "connectors", "value": "slack"}}}
```
409 if the name is taken. `next` only when connectors were given (the agent's resolver exists only after registration).

### `POST /tx/set-text`
```json
{"name": "newbie", "key": "connectors", "value": "slack,github"}
```
`key`: `a2a | skills | version | connectors` (the keys owner + runtime may write). `connectors` validated/normalized.
```json
{"to": "<agent's PermissionedResolver>", "data": "0x...", "value": "0"}
```
404 if the name is not registered. Send from the owner or runtime key.

## Tasks

Lifecycle: wallet sends USDC `approve` + `escrow.createTask(bounty, specHash, agentIds)` -> `POST /tasks/{id}/run {spec}`
-> orchestrator plans, agents submit stages, judge scores, split proposed -> creator + agent owners `approve`
(or `dispute`) on the escrow.

Spec text: plain text, or JSON `{"description": "...", "connectors": ["github"]}` when connectors are required.
The whole string is hashed into the onchain `specHash`, so required connectors are tamper-proof.

### `POST /tx/create-task`
```json
{"description": "Ship a dashboard ...", "connectors": ["postgres", "github"], "agents": [2, 3], "bounty": "500000000"}
```
Validates ids, bounty > 0, connectors known, and that the team (live ENS records) covers every required connector.
```json
{"spec": "{\"description\":\"Ship a dashboard ...\",\"connectors\":[\"postgres\",\"github\"]}",
 "specHash": "0xaac4...", "connectors": ["postgres", "github"],
 "approve": {"to": "<USDC>", "data": "0x095ea7b3...", "value": "0"},
 "createTask": {"to": "<TaskEscrow>", "data": "0x...", "value": "0"},
 "next": {"method": "POST", "path": "/tasks/{id}/run", "body": {"spec": "..."}, "id": "TaskCreated(id) from the createTask receipt"}}
```
Uncovered: `400 {"error": "team cannot cover required connectors", "missing": ["github"]}`.

### `POST /tasks/{id}/run`
```json
{"spec": "<exact spec string>"}
```
Stores the spec in Postgres if `keccak256(spec) == specHash` (else 400) and the team covers its connectors (else 400 +
`missing`), then asks the orchestrator to plan. `spec` may be omitted once stored (re-kick).
Returns the orchestrator's task (`taskId, spec, planHash, stages, split, txs, status`).
Orchestrator unreachable: `502 {"error": "...", "specStored": true}`; the orchestrator plans stored funded specs on its next start.

### `GET /tasks`
All tasks (id 1..taskCount), each as below.

### `GET /tasks/{id}`
Live escrow/staking state + Postgres (spec, plan, outputs, events). 404 if id out of range.
```json
{
  "id": 4, "state": "SplitProposed", "creator": "0x...", "bounty": "500000000", "deadline": 1796461036,
  "specHash": "0xaac4...", "planHash": "0x3c3c...", "spec": "...", "connectors": ["postgres", "github"],
  "orchestratorStatus": "split_proposed", "orchestratorError": null,
  "agents": [2, 3],
  "stages": [{"index": 0, "agentId": 2, "status": "submitted", "resultHash": "0x...",
              "agent": "analyst.agents.paycall.eth", "title": "Query payments DB", "instructions": "...",
              "connectors": ["postgres"], "output": "# ...", "score": 35, "rationale": "..."}],
  "scores": [35, 15], "proposedSplit": [7000, 3000], "split": [7000, 3000],
  "approvals": [{"by": "0x...", "tx": "0x..."}],
  "dispute": null,
  "settlement": [{"type": "Payout", "tx": "0x...", "args": {"usdc": "...", "buybackUsdc": "..."}}],
  "orchestratorTxs": {"setPlan": "0x...", "ensA2a": "0x...", "proposeSplit": "0x..."},
  "events": [{"type": "TaskCreated", "contract": "escrow", "block": 12275001, "tx": "0x...", "logIndex": 3, "taskId": 4, "args": {}}]
}
```
`state`: `None Funded Planned InProgress Delivered SplitProposed Settled Disputed Resolved` (onchain).
`orchestratorStatus`: `planning planned in_progress judging split_proposed failed` or null (never run); `orchestratorError` when failed.
Stage keys `agent/title/instructions/connectors/output/score/rationale` are absent until planned/submitted/judged;
`output` is stored only if its keccak equals the onchain `resultHash`. `dispute`: `{deadline, done, resolvers: [{resolver, ruling: [bps]}]}`.

## Resolvers

### `GET /resolvers`
```json
[{"name": "resolver-1.resolvers.paycall.eth", "wallet": "0x...", "stake": "100000000000000000000", "busy": 0,
  "slashed": [{"taskId": 2, "amount": "50000000000000000000", "tx": "0x..."}], "bloxchain": {}}]
```

## Events (SSE)

### `GET /events[?replay]`
`text/event-stream`, one `data: <json>` per indexed contract event (escrow, staking, registry), in chain order.
`?replay` first sends every stored event. Same shape as `events[]` above:
```
data: {"type":"StageSubmitted","contract":"escrow","block":12275003,"tx":"0x...","logIndex":0,"taskId":4,"args":{"id":"4","stage":"0","agentId":"2","result":"0x..."}}
```
Types: escrow `TaskCreated PlanSet StageSubmitted SplitProposed Approved Disputed Settled Payout`; staking `Staked Unstaked
DisputeOpened RulingSubmitted Slashed Rewarded DisputeResolved`; registry `AgentRegistered ResolverRegistered TaskNamed
OperatorSet ReputationSet`. A slow client may miss live events: re-read `GET /tasks/{id}` on reconnect.

## Storage (Postgres)

Migrations embedded in `services/db/migrations`, applied by api and orchestrator at startup.
`agents` (registry + ENS cache), `tasks` (onchain mirror + spec + orchestrator status/plan/split/txs, planner/model),
`stages` (plan + outputs + scores), `events` (unique `tx, log_index`), `metatx`, `cursors` (indexer position).
Indexer resumes from its cursor minus 12 blocks and drops stored logs a rescan no longer returns (reorgs).

## Runner

Go service `services/cmd/runner`, port `8083 + PORT_OFFSET` (`RUNNER_PORT`). Hosted-agent sessions, env injection, A2A gateway.
Same conventions as above. Bearer = `Authorization: Bearer <token>` (or `?token=` for EventSource).

### `POST /auth/nonce`
```json
{"nonce": "9f2c...", "message": "paycall:9f2c..."}
```
Single use, valid 5 min.

### `POST /auth`
```json
{"address": "0x...", "nonce": "9f2c...", "signature": "0x<65 bytes, EIP-191 personal_sign of message>"}
```
-> `{"token": "...", "expiresAt": "...", "address": "0x..."}` (1 h). 401 on unknown/expired/reused nonce or signer mismatch.

### `GET /hosted-agents`
```json
[{"agentId": 1, "name": "researcher.agents.paycall.eth", "label": "researcher", "image": "paycall/researcher:dev",
  "pricePerHour": "1000000", "hirerEnvKeys": ["RESEARCH_TOPIC_HINT"]}]
```
Never returns env values.

### `POST /hosted-agents` (bearer = registry owner of `agentId`)
```json
{"agentId": 1, "image": "paycall/researcher:dev", "hirerEnvKeys": ["RESEARCH_TOPIC_HINT"],
 "devEnv": {"LLM_API_KEY": "..."}, "pricePerHour": "1000000"}
```
Upsert. `devEnv` is AES-256-GCM encrypted with `PAYCALL_ENV_KEY`; omit it to keep the stored one. `pricePerHour` comes from
`AgentRegistry.pricePerHour` when the registry has it (the body value is used only otherwise). Env names `[A-Za-z_][A-Za-z0-9_]*`;
`PAYCALL_*` is reserved. 403 if the caller is not the owner.
`image`: any ref Lightsail can pull (public registries), or a local image the runner host pushes (`IMAGE_PUSH`).
Container contract: listen on 8080, public `GET /.well-known/agent-card.json` (health check), require `Bearer $PAYCALL_SESSION_TOKEN` elsewhere.

### `POST /sessions` (bearer = hirer)
```json
{"sessions": [{"sessionId": 12, "env": {"RESEARCH_TOPIC_HINT": "rollups"}}, {"sessionId": 13}]}
```
`sessionId` = `Billing.open` result. Billing deployed: the session must be open onchain and its `hirer` = caller, and `agentId` is
taken from it. No Billing in the deployments json (dev): give `agentId`; `sessionId` is optional and allocated if missing.
`env` keys must be in the agent's `hirerEnvKeys` (else 400); stored encrypted and deleted when the session ends.
Sessions in one request are peers. Each sandbox gets
`PAYCALL_PEERS='[{"name":"writer","url":"<gateway url>","token":"<own session token>"}]'`.
-> `202` with the sessions (`status: provisioning`). 409 if the id exists, 503 at `PAYCALL_MAX_SANDBOXES` live sandboxes.

Session shape:
```json
{"id": 12, "agentId": 1, "hirer": "0x...", "status": "running", "serviceName": "paycall-anvil0-s12",
 "gatewayUrl": "http://127.0.0.1:8083/sessions/12/a2a", "cardUrl": ".../sessions/12/a2a/.well-known/agent-card.json",
 "peers": [13], "createdAt": "...", "startedAt": "...", "stoppedAt": null, "charged": "1000000", "error": null}
```
`status`: `provisioning running stopping closed failed`. `charged` = onchain `Billing.charged` (USDC 6 dp).

### `GET /sessions[?hirer=0x..]` (bearer)
The caller's sessions. `hirer` must be the caller (else 403).

### `GET /sessions/{id}` (bearer = hirer)
One session; 403 if it belongs to someone else.

### `POST /sessions/{id}/stop` (bearer = hirer)
`202` with `status: stopping`. The runner deletes the sandbox, calls `Billing.close` (final charge + refund) and wipes the hirer env,
then sets `closed`. 409 if not live.

### `GET /sessions/{id}/events` (bearer = hirer)
SSE `event: status` with the session shape on every change; ends at `closed`/`failed`.

### `/sessions/{id}/a2a/*` (gateway)
Reverse proxy to the sandbox (`/sessions/12/a2a/a2a/jsonrpc` -> `<sandbox>/a2a/jsonrpc`). Auth: the hirer's bearer, or the
`PAYCALL_SESSION_TOKEN` of another running session of the same hirer (peer calls). The caller's credentials are replaced
with `Authorization: Bearer <session token>`. `GET .../.well-known/agent-card.json` is public, and absolute URLs in it are
rewritten to the gateway. 409 unless `running`.

### `GET /health`
`{"ok": true, "billing": true}`. `billing` = a Billing address is configured.

Env: `PAYCALL_ENV_KEY` (required, 32 bytes hex), `AWS_PROFILE`/`AWS_REGION` (us-east-1), `LIGHTSAIL_POWER` (nano),
`SANDBOX` (`lightsail` | `docker`), `SANDBOX_PREFIX` (infra/env.sh: `paycall-<env><offset>-s`), `PAYCALL_MAX_SANDBOXES` (5),
`BILLING_TICK` (1h), `BILLER_KEY` (default anvil mnemonic #17), `RUNNER_PUBLIC_URL`, `IMAGE_PUSH` (`lightsailctl` | registry prefix),
`DEPLOYMENTS`, `RPC_URL`, `DATABASE_URL`.
Storage: `hosted_agents`, `sessions`, `session_env` (migration `002_hosted.sql`).
