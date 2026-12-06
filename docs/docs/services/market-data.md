---
sidebar_position: 2
title: Market Data
---

# Market Data Service


Go, port 8082. Single source of market truth for the desk. No LLM.

## Role

- Fetch, normalize and cache prices, candles, funding and news.
- Publish ticks to Redis (`tick.*`, `px:*` keys with TTL).
- **h-token catalog** from `contracts/deployments/testnet.json` (symbol, address, decimals, kind, Hyperliquid source).
- **Price bot** (`internal/pricebot`): `POST /pricebot/sync {symbols}` runs `PriceOracle.setPrices` + HCS `px` message. It reads the latest Hyperliquid tick from Redis and clamps each step to 950 bps, returning the `clamped` symbols. It answers `503 pricebot_disabled` without `HEDERA_TESTNET_OPERATOR_KEY` and an oracle address. It also posts every h-token on start and every 5 minutes, and the executor calls it before each trade and settle ([Pricing and NAV](../mechanics/pricing-and-nav.md)).

```mermaid
flowchart LR
  HL["Hyperliquid"] --> MD
  BN["Binance"] --> MD
  RSS["RSS + SEC EDGAR"] --> MD
  MD["Market Data"] --> RD[("Redis<br/>tick.*, px:*")]
  MD --> PB["Price bot"]
  PB --> OR["PriceOracle"]
  PB --> HCS[("HCS prices")]
  MD -- "SSE /stream" --> UI["Dashboard"]
```

## Sources

| Domain | Source |
|---|---|
| h-token prices | Hyperliquid `allMids` (crypto) + `metaAndAssetCtxs` dex `xyz` (stocks, indices) |
| Candles / history | Binance (spot + futures) + Hyperliquid (REST and WebSocket) |
| Perp context | funding, OI, mark (Hyperliquid, Binance) for the derivatives analyst |
| News | RSS (CoinDesk, CoinTelegraph) + SEC EDGAR 8-K, keyless |
| Cross-checks | SaucerSwap, SODAX, Chainlink (divergence events) |

## API

`/price` · `/history` · `/pools` · `/quote` · `/sodax/tokens` · `/stocks` · `/pairs` · `/funding` · `/news` · `/htokens` · `POST /pricebot/sync` · `GET /pricebot/status` · SSE `/stream`, `/events/stream` · `/health`. Every response carries `source`, `ts`, `stale`.

## Freshness

Stale data makes the strategy engine and risk gate refuse to act. Divergence between sources emits `data.divergence`.
