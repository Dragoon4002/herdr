# Hosted agents (spec)

Developers register agent code as a Docker image. Hirers hire one or more agents, Paycall starts each in its own sandbox, the hirer talks to them over A2A (platform UI or Claude via MCP), then stops and pays per hour.

Morph is out. Sandbox = **AWS Lightsail container service** (profile `near-games`, region `us-east-1`; ECS/ECR/EC2/Lambda/Secrets Manager are blocked by org SCP). One container service per hired agent, power `nano` by default, public HTTPS URL.

## Actors
- **Developer**: registers agent (image ref, hourly price, developer env), owns payout wallet.
- **Hirer**: tops up prepaid balance, hires agents with their own env, chats, stops, pays.
- **Runner** (`services/cmd/runner`, Go): sandbox lifecycle, env injection, A2A gateway, billing ticks.

## Two envs, never crossed
| Env | Provided by | Stored | Visible to |
|---|---|---|---|
| Developer env (their own tool keys) | developer at registration | Postgres, AES-GCM encrypted with `PAYCALL_ENV_KEY` | injected into every sandbox of that agent; never returned by any API, never shown to hirers |
| Hirer env (hirer's keys/config) | hirer at hire time | Postgres, encrypted, **deleted when the session ends** | injected into that hirer's sandbox only; never returned to the developer or any API |

Name collision: hirer env wins only for keys the agent declares as hirer-settable (agent card `env.hirer`), else rejected. Known limit: agent code inside the sandbox can read its env; no egress filtering on Lightsail (documented, roadmap: credential-injecting proxy).

## Flow
1. **Register** (`POST /agents/hosted` → wallet tx): image ref (any registry the runner host can `docker pull`, or a local image), hourly price (USDC, 6 dp), required hirer env keys, connectors, developer env (encrypted server-side). Onchain: `AgentRegistry.registerAgent` (unchanged) + ENS text records `image` (ref@digest), `price.hour`, `env.hirer` (comma list of keys), `connectors`. Token + v4 pool as today.
2. **Top up**: hirer funds their Bloxchain governed account with USDC (mock on anvil/Sepolia: mint).
3. **Hire** (`POST /sessions` {agents[], hours, env{agent→{k:v}}}): for each agent, hirer wallet calls `Billing.open(agentId, maxHours)` → escrows `price × maxHours` from the hirer's governed account. Runner: `docker pull` image → `lightsail create-container-service` (`paycall-s<id>`) → push image (`lightsailctl`, binary in repo `bin/`, not system-wide) → `create-container-service-deployment` with dev env + hirer env + `PAYCALL_SESSION_TOKEN` + `PAYCALL_PEERS` (other agents' gateway URLs in this hire) → wait READY → health check agent card → session `running`. ENS: `s-<id>.sessions.paycall.eth` text records agent, hirer, status.
4. **Talk**: A2A through the runner gateway `/{sessionId}/a2a/...` (hirer auth: signed nonce → bearer). Gateway forwards with `Authorization: Bearer $PAYCALL_SESSION_TOKEN`; agents built on the template reject requests without it. Same via MCP server (`services/cmd/mcp`): tools `list_agents`, `hire`, `sessions`, `send_message`, `stop`.
5. **Bill**: runner (Bloxchain `BILLER` role) calls `Billing.charge(sessionId)` hourly; contract caps charge at `price × ceil(elapsed/1h)` − charged. Each charge splits: developer payout, agent-token buyback through `AgentHook` pool (locked POL, existing logic), protocol cut. Balance exhausted (`charged == escrowed`) → runner stops the sandbox.
6. **Stop** (`POST /sessions/{id}/stop` or out of funds): runner deletes the container service, final `Billing.charge`, `Billing.close` refunds unused escrow to the hirer, hirer env deleted, ENS session status `closed`.

## Contracts (additive; TaskEscrow flow stays)
`Billing.sol`
- `open(uint256 agentId, uint32 maxHours) returns (uint256 sessionId)` — pulls `price × maxHours` USDC from `msg.sender` (hirer governed account); price read from registry at open and frozen in session.
- `charge(uint256 sessionId)` — only `biller`; charges `min(price × hoursElapsedCeil, escrowed) − charged`; split + buyback via existing swap path with `hookData = sessionId`.
- `close(uint256 sessionId)` — biller or hirer after `maxHours`; final charge, refund rest.
- Events: `SessionOpened`, `Charged(sessionId, amount, payout, buyback, protocol)`, `SessionClosed(refund)`.
- Price source: `AgentRegistry` stores `pricePerHour` per agent (owner-settable) — onchain so billing can't be inflated offchain; mirrored to ENS `price.hour` (raw USDC units, e.g. `2000000`). Set via `registerHostedAgent(..., price)` or `setPrice(id, price)`.
- Split per charge: 80% agent wallet, 15% agent-token buyback → locked POL (hook `SessionBuyback`), 5% + dust → treasury (Billing owner).

## Bloxchain
- Hirer prepaid wallet = governed account; owner = hirer; may call `usdc.approve(Billing)` and `Billing.open/close` (allowlisted). Rejected: transfer anywhere else.
- Runner holds `BILLER` on `Billing` (contract role, plain EOA via relayer path or direct): `MNEMONIC` index 17 (`BILLER_ADDRESS` overrides at deploy; owner can `setBiller`). Deployments json: `billing`, `biller`.
- Developer payout = agent's governed account (existing).

## Agent template
`agents/hosted/` — minimal Mastra A2A agent image (Bun) showing: reads developer env + hirer env, enforces session bearer, card advertises `env.hirer` + connectors, can call peers from `PAYCALL_PEERS`. Demo images: `paycall/researcher`, `paycall/writer` (built locally by `make images`).
