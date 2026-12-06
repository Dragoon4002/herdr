---
sidebar_position: 1
title: Herdr Desk
---

# Herdr Desk


The manager's **private, self-hosted** AI trading desk (`docker compose up`, one browser UI).

## Services

| Service | Lang | Role | Holds key? |
|---|---|---|---|
| [Orchestrator](../services/orchestrator.md) | Go (ADK Go) | chat, AI committee, decision records, auth | no |
| [Market Data](../services/market-data.md) | Go | Hyperliquid + other prices, news, history, price bot | operator key (oracle poster) |
| [Strategy Engine](../services/strategy-engine.md) | Go | always-on watchdog: monitors, strategies, scheduler, event log | no |
| [Forecast](../services/forecast.md) | Python (Kronos) | 100-path forecast, p_up filter, stop band | no |
| [Executor](../services/executor.md) | Go | risk gate, approvals, limits, mode, vault trades, fund create / settle | operator key (vault executor) |
| [Dashboard](../services/dashboard.md) | Next.js | UI incl. fund screen | no |

Infra: Postgres (state, events, memory), Redis (ticks, cache), Caddy (one origin, auth), optional Ollama. See [Data and coupling](../data/data-and-coupling.md).

## Roles

| Role | Who |
|---|---|
| Front desk | Orchestrator chat |
| Investment team | committee sub-agents (analysts, bull vs bear, trader, risk team, PM) |
| Risk officer | deterministic risk gate (code, no LLM, cannot be argued with) |
| Trader | Executor, then `FundVault.trade` |
| Final authority | the manager: approvals, limits, kill switch |

## Pipeline (per trigger)

```mermaid
flowchart TB
  T["TRIGGER<br/>chat / Run committee now / monitor / strategy / schedule"] --> S1["1 SNAPSHOT<br/>prices, news, history, vault holdings + mandate"]
  S1 --> S2{"2 FILTER<br/>Kronos p_up >= threshold?"}
  S2 -- "no" --> SKIP["stop, log skipped"]
  S2 -- "yes (chat / manual skip filter)" --> S3["3 COMMITTEE<br/>analysts + legends, bull vs bear, trader, risk team, PM"]
  S3 --> S4{"4 RISK GATE"}
  S4 -- "deny" --> D["logged with reason"]
  S4 -- "needs_approval" --> A["human approval"]
  A --> S5
  S4 -- "allow" --> S5["5 EXECUTE<br/>paper ledger or testnet-live vault.trade"]
  S5 --> S6["6 AUDIT<br/>HCS decision + trade"]
  S6 --> S7["7 SETTLE<br/>daily grading, lessons memory"]
```

Details: [Committee](../ai/committee.md), [Risk gate](../ai/risk-gate.md).

## Modes

| Mode | Execution | Chain |
|---|---|---|
| Paper | simulated fills, virtual portfolio | none |
| Testnet-live | through the fund's vault and HerdrVenue | Hedera testnet + HCS |

Paper to live is a loosening, so it needs a typed human confirmation.

## Fund screen

Create fund (name, symbol, allowlist, TVL cap, max trade %), then identity + vault. Shows NAV, share price, holdings, pending deposits / redemptions, **Settle now**, identity badge (UAID, topics) and HashScan links.

## Access

Login with passphrase (setup code on first boot), session cookie, Caddy `forward_auth` (planned). Secrets encrypted at rest (AES-256-GCM, master key file). See [Onboarding](onboarding.md).
