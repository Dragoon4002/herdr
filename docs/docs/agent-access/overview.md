---
sidebar_position: 1
title: Agent Access (Planned)
---

# Agent Access (Skills + CLI)

:::note
Planned feature, not part of the current release.
:::

Users run and operate Herdr from their own agent: **Claude Code, Codex, opencode**. The skill / `AGENTS.md` is both installer and operator manual.

```mermaid
sequenceDiagram
  participant U as User
  participant A as Agent (Claude Code / Codex / opencode)
  participant D as Docker (same machine)
  participant H as herdr CLI
  U->>A: "set up herdr" / "how is my portfolio?"
  A->>A: load SKILL.md or AGENTS.md
  A->>D: check docker, git clone, docker compose up -d
  D-->>A: /health ok
  A-->>U: open http://localhost:8000 to finish setup (human-only)
  A->>H: herdr status / portfolio / analyze --json
```

Herdr always runs next to the agent, so everything is on localhost with no public agent endpoint. Users with a Claude / ChatGPT subscription use it through their own official client; Herdr never offers subscription login ([LLM connections](../ai/llm-connections.md)).

## Deliverables

1. **`integrations/claude-code/herdr/SKILL.md`**: triggers (herdr, portfolio, trade, backtest, monitor, strategy); sections Setup, Operate, Safety rules, Troubleshooting.
2. **`integrations/AGENTS.md`**: same content for Codex + opencode. One source (`integrations/agent-guide.md`) generates both via `make integrations`.
3. **`herdr` CLI** (`cmd/herdr`, Go): every command supports `--json`; run as `docker compose exec orchestrator herdr ...` (wrapper `./herdr`).
4. **MCP (optional)**: same commands as typed tools on loopback `127.0.0.1:7070/mcp`, scoped bearer token from Dashboard, Settings, Connected agents.
5. **Claude Code plugin**: skill + MCP config bundled.

## CLI commands

| Area | Commands |
|---|---|
| Status | `herdr status` (services, mode PAPER/LIVE, lock state, LLM configured?) |
| Portfolio | `herdr portfolio`, `positions`, `orders` |
| Market | `herdr price <asset>`, `candles <asset> --tf 1h`, `funding <sym>`, `news <asset>`, `fundamentals <ticker>` |
| Forecast | `herdr forecast <asset>` |
| Analysis | `herdr analyze <asset>` (needs Herdr LLM); `--async` then `herdr jobs get <id>` |
| Trading | `herdr propose <side> <asset> <amount>` (full pipeline) · `herdr intent ... --stop --target` (agent-is-brain, risk gate only) · `cancel <order>` · `pause` |
| Strategies | `herdr strategy validate <spec.json>`, `create` (paper), `backtest`, `list`, `stop` |
| Monitors | `herdr monitor create/list/delete` |
| Decisions | `herdr decisions [--asset]`, `herdr decision <id>` |
| Inbox | `herdr inbox`, `herdr inbox ack <id>` |
| Limits | `herdr limits`, `herdr limits propose <key> <value>` |

## Two working modes

| Mode | Who reasons | Path |
|---|---|---|
| **Herdr thinks** | Herdr's committee (its configured LLM) | `analyze` / `propose`, full pipeline |
| **Agent is the brain** | the user's agent | data commands, `intent`, risk gate + approvals only |

Both end at the **risk gate**. Agent-originated decisions are tagged `source: agent:<client>` in decisions and HCS.

## LLM-less mode

Onboarding offers "I'll use my own agent", so no Herdr-side LLM.

| Works without Herdr LLM | Needs Herdr LLM |
|---|---|
| market data, news, fundamentals, Kronos | `analyze` (committee + legends) |
| risk gate, paper/live execution, approvals, kill switch | dashboard chat |
| portfolio, orders, HCS audit | AI wake-ups while the agent is closed |
| backtests; rule-based strategies/monitors 24/7 (`require_committee: false`) | plain-English strategy compiler |
| | lessons / reflection memory |

Judgment-needed events go to the **agent inbox** (plus dashboard / Telegram alert). Herdr never launches the user's agent CLI itself.

## Safety (the skill states them; the server enforces them)

- The agent never handles the wallet key or passphrase; no CLI/MCP command prints or accepts keys.
- **Human-only actions are not available in CLI/MCP at all**: approving trades, loosening limits, paper to live, key export, LLM connection edits, token management.
- A denied trade is never retried smaller to slip under limits; always show the risk-gate result.
- Always state the current mode (PAPER/LIVE) before acting; default paper.
- Per-client rate limit + daily cap on committee runs.
- Every CLI/MCP call is logged to `shared.events` (`agent.call`).
