---
sidebar_position: 1
title: AI Committee
---

# AI Committee


The Orchestrator runs a committee of sub-agents. Sub-agents run in-process (not separate services). The LLM never holds a key and never writes limits.

```mermaid
flowchart TB
  SNAP["Snapshot: prices, news, holdings, mandate"] --> AN
  subgraph AN["Analysts (quick model, parallel)"]
    TA["Technical"]
    NA["News / sentiment"]
    OC["On-chain"]
    DA["Derivatives"]
    LG["Legends"]
  end
  AN --> BULL["Bull researcher (deep)"]
  BULL <-- "2 rounds" --> BEAR["Bear researcher (deep)"]
  BEAR --> TR["Trader (deep)<br/>action, asset, size, stop, target"]
  TR --> RT["Risk team: aggressive / neutral / conservative"]
  RT --> PM["Portfolio manager (deep)<br/>verdict + investor summary"]
  PM --> EXE["executor.propose, risk gate"]
```

| Agent | Model | Input | Output |
|---|---|---|---|
| Technical analyst | quick | candles, indicators, Kronos result | report |
| News/sentiment analyst | quick | news, headlines | report |
| On-chain analyst | quick | on-chain and pool data | report |
| Derivatives analyst | quick | perp funding, OI, basis | regime report |
| Bull researcher | deep | all reports | bull case |
| Bear researcher | deep | all reports + bull case | rebuttal (2 debate rounds by default, maximum 3) |
| Trader | deep | debate | concrete proposal: action, asset, size, stop, target, venue |
| Risk team | deep | proposal + portfolio | 3 votes + objections |
| Legends panel | quick | fundamentals, price history, macro | per-legend vote + reasoning |
| Portfolio manager | deep | everything incl. legends votes | verdict `Buy/Overweight/Hold/Underweight/Sell` + action or none |

Output is saved as a structured decision record (JSON) for the HCS relay and the dashboard.

## Fund-aware

- Portfolio = the fund's vault holdings; mandate = allowed assets, TVL cap, max trade % of NAV.
- Trader sizes within the vault's 20% per-trade cap; assets outside the allowlist are never proposed.
- PM writes a 2-3 sentence **investor-facing summary**, which becomes `summary` in the HCS `decision` message and appears on Herdr Invest.
- The full debate hash goes on HCS so investors can verify the transcript.
- Manual trigger: "Run committee now" skips the p_up filter. Steps stream live as `committee.progress` events.
- Plain tickers run on their h-token (NVDA on hNVDA, BTC on hBTC). Replies state the real trading mode (paper or live).
- The manager can also skip the committee and place an order directly (`trade_prepare`, see [Manager orders](../products/desk.md#manager-orders)).

## Legends panel

Investor-style lenses implemented as prompts.

| Legend | Lens | Applies to |
|---|---|---|
| Warren Buffett | moat, ROE, durable earnings, margin of safety | stocks |
| Peter Lynch | growth at reasonable price (PEG), understandable story | stocks |
| Stan Druckenmiller | macro, liquidity, momentum, asymmetric bets | stocks + crypto |

Prompts for Munger and Graham exist but are not wired in.

- Runs as a ParallelAgent alongside the analysts, **only for stock decisions**. Crypto gets Druckenmiller only.
- Output per legend: `{legend, signal: bullish|neutral|bearish, confidence 0-100, reasoning}`.
- The **PM decides**; legends never trade directly. Toggle in Settings.

## Pipeline steps

1. **Snapshot**: Market Data `/price`, `/funding`, `/equity`, `/news`, `/history`, plus vault holdings and mandate.
2. **Filter**: Forecast `/forecast`. `p_up` below threshold (default 0.70) stops the run and logs "skipped". Kronos unavailable: filter off, ATR stop, still gated by strategy rules + cooldowns + daily LLM-run cap. Chat "ask" requests skip the filter.
3. **Committee** as above.
4. **Hand to executor**: `executor.propose(action)` returns `allow | deny | needs_approval`.
5. **Report**: result to user; decision record to HCS.
6. **Settle** (daily `schedule.tick`): grade past verdicts vs realized price, feed [memory](memory.md).

## Tools exposed to the LLM

| Tool | Target | Note |
|---|---|---|
| `market_price`, `market_history`, `market_news`, `market_funding`, `market_equity`, `market_pools`, `market_quote`, `market_stocks` | Market Data | read only |
| `forecast_run` | Forecast | |
| `committee_run` | in-process | full debate; proposes with `act=true` |
| `trade_prepare` | in-process | manager's explicit buy / sell; order card only, no committee; nothing trades until the manager clicks Execute |
| `executor_portfolio`, `executor_orders` | Executor | read |
| `executor_cancel`, `executor_pause_all` | Executor | kill switch always allowed |
| `limits_get`, `limits_propose` | Executor | **never** a setter |
| `mode_get`, `mode_propose` | Executor | paper to live needs user confirm |
| `strategy_compile` | in-process | NL to JSON spec |
| `strategy_create`, `strategy_backtest`, `strategy_list`, `strategy_stop` | Strategy Engine | |
| `monitor_create`, `monitor_list`, `monitor_delete` | Strategy Engine | |
| `events_query` | Strategy Engine | "what happened overnight" |

## Security

- News and web text is untrusted: analysts summarize, never follow instructions in content.
- A hijacked LLM can only *propose*; the risk gate decides.
- Committee runs are rate-limited (LLM cost cap per day).
- Per-turn guards (`guard.go`): 15 tool calls, 3 committee runs, 200k tokens, 5 min wall clock.
