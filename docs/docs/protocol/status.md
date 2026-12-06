---
sidebar_position: 2
title: Implementation Status
---

# Implementation Status

Everything described in these docs has a counterpart in the repository except the items listed under **Not built**. The docs target the Hedera **testnet** deployment.

## Built

| Area | Location | Notes |
|---|---|---|
| Smart contracts | `contracts/src` | `HToken`, `PriceOracle`, `HerdrVenue`, `FundVault`, `FundFactory`, `Faucet`; Foundry tests; deployed to testnet (`contracts/deployments/testnet.json`) |
| Executor | `internal/executor`, `cmd/executor` | risk gate, limits, approvals, paper ledger, vault trades, wallet, limit orders, MCP server |
| Orchestrator | `internal/orchestrator`, `cmd/orchestrator` | chat, committee, auth, inbox, LLM gateway, HCS relay |
| Market Data and price bot | `internal/marketdata`, `internal/pricebot` | Hyperliquid, Binance, SaucerSwap, SODAX, news, SSE, oracle posting |
| Strategy Engine | `internal/strategy`, `sandbox/` | spec and Python strategies, backtests, monitors, scheduler |
| Forecast | `forecast/` | Kronos service, CPU and GPU images |
| HCS and identity | `internal/hcs`, `internal/identity`, `cmd/herdr-hcs` | topics, messages, HCS-14 UAID, HCS-11 profile |
| Desk dashboard | `web/` | Next.js app served by Caddy |
| Herdr Invest | `invest/` | static Next.js site, single-fund mode, invite-only deposits |
| Manager orders | `internal/orchestrator` | direct orders from chat skip the committee; Execute through the risk gate or the human-only skip |
| Installer | `install.sh` | one-command install with GPU detection |
| Landing | `landing/` | marketing site |
| Infra | `deploy/`, `db/migrations` | compose stack, Caddy gateway with `forward_auth`, goose migrations |

## Not built

| Item | State |
|---|---|
| `herdr` CLI, agent skills, loopback MCP for external agents | planned ([Agent Access](../agent-access/overview.md)); the orchestrator already has agent tokens and an inbox |
| Mainnet vault venues | SaucerSwap and SODAX venue code exists in the executor but is not wired to `FundVault` |
| Strategy promotion rule (backtest, paper days, live) | not enforced in code |
| On-chain pause from the kill switch | the kill switch sets a database flag only; see [Limitations](limitations.md) |

## Network

The compose stack selects the network with `HERDR_NETWORK` and defaults to testnet. `.env.example` still lists a mainnet `MIRROR_NODE_URL`; clear it or set the testnet mirror so the desk reads testnet.
