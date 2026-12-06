---
sidebar_position: 2
title: Risk Gate and Safety
---

# Risk Gate and Safety


The risk gate lives in the [Executor](../services/executor.md). It is deterministic code, never calls an LLM, and runs before every action with no bypass.

```mermaid
flowchart LR
  P["POST /propose"] --> C1{"paused?"}
  C1 -- "fail" --> DENY
  C1 --> C2{"mode match,<br/>fresh price"}
  C2 -- "fail" --> DENY
  C2 --> C3{"caps: per-trade, daily,<br/>risk, position, drawdown"}
  C3 -- "fail" --> DENY
  C3 --> C4{"slippage, oracle deviation,<br/>p_up, cooldown, pair, balance"}
  C4 -- "fail" --> DENY["denied (reason logged)"]
  C4 --> C5{"above approval threshold?"}
  C5 -- "yes" --> APP["pending_approval<br/>re-run gate on approve"]
  C5 -- "no" --> EXEC["executed"]
```

## Checks (first fail wins)

In order (`internal/executor/riskgate/riskgate.go`): `paused` · `mode_mismatch` · `drawdown_kill` · `cooldown` · `pair_unsupported` · `sodax_key_missing` · `market_closed` · `stale_price` · `quote_unavailable` · `insufficient_balance` · `per_trade_cap` · `daily_cap` · `risk_per_trade` · `max_position` · `slippage` · `oracle_unavailable` · `oracle_deviation` · `forecast_filter`.

- `source` is set server-side (`committee`, `rule:*`, `agent:*`, `user`). The `forecast_filter` (p_up at or above the minimum) applies only to buys from AI sources; it is off when the limit is 0 or the forecast service is off. Human buys skip it.
- Duplicate `decision_id` returns 409. Unclear broadcasts become `unknown` and count toward caps until reconciled.
- A drawdown breach auto-sets the paused flag.
- On-chain backstop: the vault enforces allowlist, 20% of NAV per trade or less, output to vault, no withdraw ([FundVault](../contracts/fund-vault.md)).

### Default limits

| Limit | Default |
|---|---|
| `risk_per_trade` | 100 bps |
| `max_position` | 2000 bps |
| `per_trade` | $20 |
| `per_day` | $50 |
| `drawdown_kill` | 1000 bps |
| `approval_above` | $20 |
| `slippage` | 100 bps |
| `oracle_deviation` | 200 bps |
| `forecast_p_up_min` | 0.70 |
| `cooldown` | 1800 s |
| `approval_ttl` | 900 s |
| `chase_max_moves` / `chase_max_distance` | 3 / 300 bps (limit-order chasing) |

## Limits

- Tighten: instant. Loosen: pending, then human confirm (`POST /limits/pending/{id}/confirm`). Paper to live: typed `GO LIVE`. Live to paper applies immediately. Modes are `paper` and `live`.
- Agents and the LLM can only propose limit changes.

## Approvals

`needs_approval` above the threshold produces a card on the dashboard (or Telegram). Approve re-runs the gate at execution time; reject / expire is logged.

## Kill switch

Pause all from any screen: sets `exec.mode.paused` so the risk gate rejects everything. Resume is human-only. It does not call vault `setPaused`.

## Loop guards (no runaway token spend)

- Events caused by an AI decision (`depth > 0`) never wake the committee.
- Monitors: hysteresis, cooldown, fire once until re-armed.
- Per-turn tool-call / committee-run / token caps; debate fixed at N rounds; 1 structured-output retry.
- Denied trades are not re-proposed within cooldown; same asset with no new info returns a cached result + backoff.
- Daily LLM token budget per connection, fail closed (`llm.budget_exhausted`).

Deterministic parts (strategy eval, risk gate, executor, Kronos) never call an LLM.
