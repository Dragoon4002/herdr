---
sidebar_position: 3
title: Strategy Engine
---

# Strategy Engine Service


Go. The always-on watchdog. No LLM, no key. To trade it must go through the orchestrator and executor.

## Role

- Hold active **strategies** and **monitors**; evaluate them on every tick / candle.
- Run **backtests** on the same evaluation code.
- Scheduler (cron): morning brief, daily settle, weekly review.
- Own the **event log**; wake the AI via Orchestrator `/trigger` only when something matters.
- Optional Telegram notifier (alerts + approval buttons).

## Concepts

- **Monitor**: single condition to action.
- **Strategy**: JSON spec with entry / exit / sizing over a timeframe, produced by the orchestrator's compiler and confirmed by the user.
- **Mode per strategy**: `backtest | paper | live`. Live only if the global executor mode allows and the promotion rule passes.

A spec is validated against `internal/strategy/spec/schema.json`:

- `venue`: `saucerswap`, `saucerswap_orderbook` or `sodax`
- `timeframe`: `1m`, `1h`, `1d` (the stored candle series)
- indicators: `sma`, `ema`, `rsi`, `atr`, `macd`, `bollinger`
- entry and exit: `all` / `any` condition trees, plus `stop` and `target` percentages
- sizing: `{type: risk_pct | fixed, value}`
- `require_committee`: route a signal through the committee or straight to the risk gate

**Python strategies** (`kind = python`) implement `on_bar(history)` and run in a sibling Docker container (`sandbox/runner.py`: unprivileged user, 60 s timeout, 20k bars, no network). This needs the host Docker socket in the compose stack.

## Loop

```mermaid
flowchart TB
  A["Redis tick.* / funding.*<br/>+ Postgres events via cursor"] --> B["update indicators,<br/>evaluate monitors + strategies"]
  B --> C{"condition hit?"}
  C -- "no" --> A
  C -- "yes" --> D["write event"]
  D --> E{"cooldown / dedup ok?"}
  E -- "no" --> A
  E -- "yes" --> F["POST orchestrator /trigger"]
  B -- "stale data" --> G["skip, emit data.stale"]
```

## Backtest

`POST /backtest {spec, from, to, initial_equity}` uses Market Data `/history`, the same evaluator and a simulated executor: fills at the next candle open (no look-ahead). Default fee is 30 bps and default equity 10000.

- **Walk-forward**: in-sample / out-of-sample, both reported.
- Report: trades, win rate, PnL %, max drawdown %, Sharpe, walk-forward split.
- Warnings are returned for: `require_committee` strategies (committee not backtested), forecast filter not applied, only the first asset backtested, fewer than 30 trades.

## Promotion

Promotion from backtest to paper to live is a manual step; no automatic promotion rule is enforced.

## Scheduler

Default jobs, editable through `POST /schedule`: `morning_brief` 08:00 UTC · `daily_settle` 00:00 UTC · `weekly_rebacktest` Mondays 03:00 UTC.

## Telegram (optional)

Alerts for severity warn and above and approval messages with Approve / Reject buttons. Configured through `GET/PUT /integrations/telegram` (human only), not environment variables.

## API

| Method | Path | Purpose |
|---|---|---|
| POST/GET/DELETE | `/strategies`, `GET /strategies/{id}`, `POST /strategies/validate` | manage strategies |
| POST/GET/DELETE | `/monitors` | manage monitors |
| POST | `/backtest` | run backtest, returns report id |
| GET | `/backtest/:id` | report |
| GET | `/events` | query event log |
| POST | `/schedule` | cron jobs |
| GET | `/health` | |

Config: `MARKET_DATA_URL`, `EXECUTOR_URL`, `DATABASE_URL`, `REDIS_URL`.
