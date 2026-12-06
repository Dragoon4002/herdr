---
sidebar_position: 5
title: Executor
---

# Executor Service


Go, port 8084 (HTTP) and 8085 (MCP, bearer token `EXECUTOR_MCP_TOKEN`). The **only service that signs trades** (as the vault's executor).

## Role

- Runs the [risk gate](../ai/risk-gate.md) before every action. Only a human manager can skip it, per order.
- Owns **mode** (paper | testnet-live), **limits**, **approvals**, kill switch.
- Testnet-live: fund trades are h-tokens against hUSDC on the `herdr` venue (HerdrVenue) at the oracle price. It asks the price bot to post the traded token's price, then calls `FundVault.trade(in, out, amountIn, minOut, decisionId)`.
- Fund lifecycle: create fund via `FundFactory` (after identity), `GET /fund` (NAV, holdings, pending, uaid, topic), settle now (`POST /fund/settle`, prices posted first), investor allowlist (`GET/POST /fund/investors`, `DELETE /fund/investors/{address}`; changes are human-only).
- Emits events and the HCS `trade` / `settle` messages.

```mermaid
flowchart LR
  ORC["Orchestrator (MCP)"] -- "propose" --> RG["Risk gate"]
  DASH["Dashboard (HTTP)"] -- "approvals, limits, mode, settle" --> RG
  RG -- "allow" --> PB["Market Data price bot<br/>sync traded token price"]
  PB --> TR["FundVault.trade"]
  RG -- "paper" --> PL["paper ledger"]
  TR --> HCS[("HCS trade message")]
  RG -- "needs_approval" --> AP["approval card"]
```

## HTTP routes

| Group | Routes |
|---|---|
| Read | `GET /portfolio`, `/orders`, `/approvals`, `/limits`, `/mode`, `/wallet`, `/decisions/hcs`, `/settings/network` |
| Trade control | `POST /propose`, `/orders/{id}/cancel`, `/approvals/{id}`, `/mode`, `/pause`, `/resume` |
| Limits | `POST /limits`, `/limits/pending/{id}/confirm` |
| Wallet | `POST /wallet/import`, `/wallet/generate`, `/wallet/unlock`; `PUT /settings/network` |
| Fund | `GET /fund`, `/funds`, `/fund/investors`; `POST /fund` (create), `/fund/settle`, `/fund/active`, `/fund/investors`; `DELETE /fund/investors/{address}` |

## Interfaces

- HTTP for the Dashboard; internal MCP (`propose`, `portfolio`, `orders`, `cancel`, `pause_all`, `limits.*`, `mode.*`, `hcs.log`) for the Orchestrator.
- `POST /propose` returns `executed | pending_approval | denied` + per-check risk results.

## Paper mode

Same surface, simulated fills at current prices, separate ledger (`mode = paper`).

## Keys

- Testnet operator key from env (`HEDERA_TESTNET_OPERATOR_KEY`), never logged or returned.
- Self-custody wallet: generate, import or unlock through the API, encrypted with argon2id + AES-GCM (`internal/executor/wallet`).
- Paper mode starts with `PAPER_BALANCE_USD` (default 10000).

## Events

`order.filled`, `order.failed`, `order.stale`, `position.changed`, `risk.breach`, `approval.pending`, `approval.timeout`, `mode.changed`, `limits.changed`. AI-caused ones carry `depth >= 1` and never wake the committee.
