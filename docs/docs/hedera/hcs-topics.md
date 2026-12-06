---
sidebar_position: 2
title: HCS Topics
---

# HCS Topics (audit trail)


| Topic | Scope | Submit key | Messages |
|---|---|---|---|
| Prices (memo `herdr prices v1`) | global | operator | `px` |
| Decisions | per fund (memo = UAID) | operator | `decision`, `trade`, `settle` |
| Profile | per fund agent (HCS-11) | operator | agent profile |

Compact JSON, 1 KB or less (over-size messages trim `summary`), about $0.0008 per message.

```mermaid
flowchart LR
  PB["Price bot"] -- "px" --> TP[("Prices topic")]
  ORC["Orchestrator verdict"] -- "committee.progress" --> RL["HCS relay"]
  RL -- "decision" --> TD[("Decisions topic (per fund)")]
  EX["Executor"] -- "trade, settle" --> TD
  TP --> MN["Mirror node"]
  TD --> MN
  MN --> INV["Herdr Invest feed"]
```

## Message formats

```json
{"t":"px","v":1,"src":"hyperliquid","ts":1733500000,"px":{"hNVDA":"135.03","hBTC":"45221.5"},"tx":"0x<oracle tx>"}
{"t":"decision","v":1,"uaid":"uaid:...","fund":"0x<vault>","id":"<decision id>","asset":"hNVDA","verdict":"Buy","conf":0.72,"pUp":0.71,"summary":"280 chars max","hash":"sha256:<full debate>","ts":1733500000}
{"t":"trade","v":1,"fund":"0x...","id":"<decision id>","in":"hUSDC","out":"hNVDA","amountIn":"1000","amountOut":"7.39","tx":"0x...","ts":0}
{"t":"settle","v":1,"fund":"0x...","nav":"10234.55","share":"1.0234","deposits":2,"redemptions":1,"tx":"0x...","ts":0}
```

- `decision.hash` = sha256 of the compact JSON `{id, asset, verdict, reports, debate}` as served by the desk, so the full debate can be checked against the on-chain hash.
- `summary` = the PM's investor-facing summary (fallback: first 280 chars of the rationale).
- The `decisionId` passed to `vault.trade` links the on-chain `Traded` event to the HCS decision.

## Reading back

`GET {mirror}/api/v1/topics/{id}/messages?order=desc&limit=50` (`message` is base64).

Herdr Invest keeps only messages whose `fund` is the vault being viewed (a fund recreated under the same name reuses its decisions topic) and links each entry to its HCS message on HashScan.

## Relay

`internal/hcs/relay` runs inside the orchestrator process. It consumes `committee.progress` verdict events, loads the decision, and publishes the `decision` message to the active fund's topic (`GET executor /fund`). At-least-once delivery; it never wakes the committee.
