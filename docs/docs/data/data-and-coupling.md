---
sidebar_position: 1
title: Data and Coupling
---

# Data and Coupling

How services store data, talk to each other, and how the agent remembers.

## Infra

```text
keygen · postgres (pgvector) · redis · orchestrator · market-data · strategy-engine · pysandbox (build only) · executor · forecast (Kronos) · caddy (serves the dashboard) · [ollama and forecast-gpu optional]
```

- **Postgres**: durable state, business events, agent memory.
- **Redis**: high-frequency ticks (pub/sub), latest-price cache, shared rate-limit counters.
- No message broker: Redis plus Postgres events cover a single-node deployment.

```mermaid
flowchart LR
  MD["Market Data"] -- "tick.* pub/sub, px:* keys" --> R[("Redis")]
  R --> SE["Strategy Engine"]
  R --> EX["Executor"]
  R --> SSE["SSE gateway"] --> UI["Dashboard"]
  SE -- "events (outbox)" --> PG[("Postgres shared.events")]
  EX -- "events (outbox)" --> PG
  PG -- "NOTIFY + cursor" --> ORC["Orchestrator"]
  PG -- "NOTIFY + cursor" --> SE
  PG -- "events/stream" --> SSE
  EX -- "important events" --> HCS[("HCS")]
```

## Transport split

| Traffic | Transport | Why |
|---|---|---|
| Ticks, depth, funding | **Redis pub/sub** | many consumers, fire-and-forget fine |
| Latest price snapshot | **Redis keys with TTL** | key gone = stale = do not trade |
| External API rate limits | **Redis counters** | shared across services |
| Business events (`order.filled`, `monitor.fired`, `risk.breach`...) | **Postgres `shared.events` + `NOTIFY`** | must never be lost; same tx as state change |
| Request / response | HTTP; MCP for executor tools | sync calls |
| Browser live feed | SSE gateway | browser cannot speak Redis/Postgres |

**Never put business events on Redis pub/sub**: a restarting subscriber loses the message.

## Redis

Channels: `tick.{venue}.{asset}`, `book.{venue}.{pair}`, `funding.{venue}.{symbol}`. Publisher is Market Data only. Payload `{asset, venue, px, ts, src}`. Subscribers use `PSUBSCRIBE` (for example `tick.*.HBAR`).

Keys: `px:{venue}:{asset}` last price (30 s TTL, `ErrStale` if missing) · `rl:{provider}:{window}` fixed-window rate-limit counters. Redis holds nothing that must survive restart.

## Postgres events (outbox)

1. A service writes the state change **and** the event row in **one transaction** (`events.Publish`).
2. `pg_notify('events', id)` runs in the same transaction, so listeners only see committed events.
3. Each consumer keeps a **cursor** (`shared.consumer_cursors`). It drains events after its cursor in batches of 100, and re-polls every 5 s if a notification is missed. A failing handler leaves the event for the next drain, so delivery is at least once.
4. Events carry `cause_id` and `depth`. `CausedBy(parent)` sets `depth = parent.depth + 1`, which the loop guards use.

Event types (`internal/events/types.go`): `monitor.fired`, `strategy.signal`, `schedule.tick`, `order.filled`, `order.failed`, `order.stale`, `position.changed`, `risk.breach`, `approval.pending`, `approval.timeout`, `mode.changed`, `limits.changed`, `data.stale`, `data.divergence`, `sodax.pair_status_changed`, `forecast.unavailable`, `llm.unavailable`, `llm.budget_exhausted`, `agent.call`. Severities: `info`, `warn`, `critical`.

## Schema

One Postgres, one schema per area. All migrations live in `db/migrations` and every service applies them at boot, serialised by a Postgres session lock. By convention a service writes only its own schema; others read through its API. Exception: `shared.events` (append-only).

```text
shared.events            id, ts, source, type, severity, payload jsonb, cause_id, depth, hcs_tx
shared.consumer_cursors  consumer, last_event_id
shared.secrets           encrypted secrets (LLM keys, headers, tokens)
shared.hcs_identities, shared.hcs_topics   agent identity and topic registry

market.candles, funding, news (full-text), sodax_tokens, sodax_pairs

exec.wallet, limits, limit_changes, mode, mode_changes, approvals,
     orders, fills, positions, sodax_intents, hcs_records

strategy.strategies (kind: spec | python), monitors, backtests, backtest_trades, schedules

agent.auth (passphrase hash)
agent.sessions (channel: dashboard | telegram | cli | mcp), messages, decisions, outcomes,
      lessons (pgvector + full-text), user_profile, llm_connections, llm_roles,
      llm_usage, api_tokens, inbox
```

### Rules

- **Money = integer smallest unit**: `numeric(38,0)` + token decimals. No floats.
- Timestamps `timestamptz`, UTC. JSONB for evolving shapes (specs, debates, reports, actions).
- `mode` column (`paper|live`) on orders / fills / positions, so paper and live never mix.
- Wallet keys only as ciphertext (`exec.wallet.key_ciphertext`); other secrets are encrypted in `shared.secrets`. LLM connection key columns were dropped in migration 0010.
- Migrations: `goose`, embedded in the binary, applied by each service at startup.
- Forecast: no DB, stateless.

Agent memory layers: [Agent memory](../ai/memory.md).
