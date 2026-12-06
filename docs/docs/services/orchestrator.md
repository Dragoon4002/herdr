---
sidebar_position: 1
title: Orchestrator
---

# Orchestrator Service


Go (Google ADK Go). The only agent the user talks to.

## Role

- **Advisor / front desk**: chat, answer questions, explain decisions, set up monitors and strategies.
- **Pipeline runner**: on chat request or `/trigger` event, runs snapshot, filter, committee, executor.
- **Host of committee sub-agents** (in-process).
- Does **not** make trade decisions itself (the PM sub-agent does) and does **not** hold keys.

## Stack

- Go + Google ADK Go, port 8081.
- LLM: any provider through the LLM gateway, see [LLM connections](../ai/llm-connections.md). The `deep` role (PM, risk team, trader, researchers) and the `quick` role (analysts, legends) are mapped to models in Settings. Models must support tool calling + JSON output.
- MCP client to the [Executor](executor.md); HTTP clients to Market Data, Forecast, Strategy Engine.
- Postgres `agent.*` schema (sessions, messages, decisions, outcomes, lessons, user profile).

## Lifecycle

```mermaid
stateDiagram-v2
  [*] --> Idle
  Idle --> Working: POST /chat (dashboard / Telegram)
  Idle --> Working: Postgres NOTIFY wake event (or POST /trigger)
  Working --> Idle: write result, sleep
```

On wake: load event + recent event-log window + positions, act, write result, sleep. It never polls streams.

## Strategy compiler

Plain-English strategy in, JSON spec out (schema in [Strategy Engine](strategy-engine.md)). The spec is shown back for confirmation before backtest. The LLM writes a **spec, not code**.

## API

| Group | Routes |
|---|---|
| Chat | `POST /chat` (SSE), `GET /sessions`, `GET /sessions/{id}/messages` |
| Decisions | `GET /decisions`, `GET /decisions/{id}`, `POST /decisions/{id}/execute` |
| Events | `POST /trigger` |
| Inbox | `GET /inbox`, `POST /inbox/{id}/ack` |
| Auth | `/auth/status`, `/auth/setup`, `/auth/login`, `/auth/logout`, `/auth/check` |
| LLM | `/llm/usage`, `/llm/connections`, `/llm/embedding`, `/llm/roles` |
| Agents | `/agent-tokens` |
| Forecast | `/forecast/latest`, `/forecast/settings` |
| Health | `GET /health` |

## Auth

A one-time 10-character setup code is logged at boot. After setup, login uses an argon2id passphrase hash, is rate-limited, and sets a Redis-backed `herdr_session` cookie (7-day TTL). Caddy calls `/auth/check` through `forward_auth` for every protected route. Requests carry an `X-Herdr-Principal` header (human or agent); agents authenticate with bearer tokens.

The HCS decision relay runs inside this process.

## Config

`MARKET_DATA_URL`, `FORECAST_URL`, `STRATEGY_URL`, `EXECUTOR_MCP_URL`, `FORECAST_P_UP_THRESHOLD`, `EMBED_*` (optional), `GROQ_API_KEY` (seeds a Groq connection), `DATABASE_URL`, `REDIS_URL`.

See [AI committee](../ai/committee.md) and [memory](../ai/memory.md).
