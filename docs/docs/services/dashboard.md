---
sidebar_position: 6
title: Dashboard
---

# Dashboard


The manager's UI. It contains no business logic and holds no key. Built with Next.js (App Router, static export served by Caddy), shadcn/ui and Tailwind, with TradingView Lightweight Charts and Recharts for charting.

It talks to the Orchestrator (chat, decisions), Executor (portfolio, approvals, limits, mode), Strategy Engine (strategies, backtests, events) and the Market Data SSE gateway (live prices).

## Routes

`/` (Chat; sessions at `/?session=id`) · `/committee` · `/fund` · `/portfolio` · `/markets`, `/markets/[asset]` · `/decisions`, `/decisions/[id]` · `/approvals` · `/orders` · `/strategies`, `/strategies/new` · `/limits` · `/settings` · `/login` · `/setup`. The kill switch lives in the app shell and is reachable from every screen.

## Screens

| Screen | What it does |
|---|---|
| **Vault** (`/fund`) | **New fund** wizard, NAV, share price, holdings, pending flows, **Settle now**, identity badge (UAID, topics), HashScan links; **Investors** panel to add or remove wallets on the deposit allowlist |
| **Onboarding** | setup code + passphrase, AI model, forecasting, wallet, connections, risk, watchlist, optional Fund step. See [Onboarding](../products/onboarding.md) |
| **Chat** | ask anything; **verdict card** (rating, confidence, bull vs bear, full debate); legends strip; act from chat via proposal card; manager orders ("buy $20 of NVDA") as order cards with **Execute** and **Execute without risk checks**; denied or failed decisions can be executed again; plain-English monitors and strategies |
| **Portfolio** | balances and positions with value, PnL and allocation; **mode badge** PAPER / TESTNET-LIVE always visible; equity curve vs kill line |
| **Markets** | watchlist with live prices; asset page with candles, Kronos forecast fan, p_up, funding / OI, news and past calls |
| **Decisions** | timeline of committee runs; full debate view (analysts, bull/bear rounds, trader, 3 risk votes, PM, gate result); **HashScan link** per decision; track record |
| **Approvals** | pending actions with risk check and expiry countdown; history |
| **Orders and activity** | open orders, fills, vault trades with HashScan links; live event feed |
| **Strategies and monitors** | list, create (chat or form), pause / resume / delete; backtest report; promote backtest, paper, live |
| **Safety** | **kill switch** on every screen; Limits page (tighten instantly, loosen with confirmation, history with HCS links); typed paper-to-live confirmation; daily spend meter |
| **Settings** | LLM connections, roles and test; legends toggle; integrations; lock and passphrase; connected agents |
| **Agent identity** | account id, HCS topic, HCS-14 identity, uptime, total decisions |

## Accessibility and motion

Motion (Framer Motion) handles UI state changes and GSAP handles choreographed sequences. Live price ticks flash only on direction change, and `prefers-reduced-motion` is respected throughout.
