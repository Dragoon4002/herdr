---
sidebar_position: 2
title: Integrations
---

# Integrations

External services Herdr talks to.

```mermaid
flowchart LR
  subgraph Herdr
    EX["Executor"]
    MD["Market Data"]
    ORC["Orchestrator"]
    FC["Forecast"]
    ST["Strategy Engine"]
  end
  EX --> HASH["Hashio JSON-RPC"]
  EX --> MIR["Mirror node"]
  MD --> HL["Hyperliquid"]
  MD --> BN["Binance"]
  MD --> NW["RSS, SEC EDGAR"]
  ORC --> LLM["OpenAI-compatible / Anthropic"]
  FC --> HF["Hugging Face Kronos weights"]
  ST --> TG["Telegram Bot API"]
```

## Hedera (testnet)

| Integration | Used by | Purpose | Status |
|---|---|---|---|
| Hashio JSON-RPC (chain 296) | Executor, price bot, Invest | contract calls: vault, factory, oracle, faucet | Used |
| Mirror node REST | Executor, HCS relay, Invest | account lookup, HCS reads, events | Used |
| HCS via `hiero-sdk-go` | identity, relay, price bot | topics + messages | Used |
| HCS-14 / HCS-11 | identity | agent UAID + profile | Used |
| HashScan links | Dashboard, Invest | proof links | Used |

## SODAX (implemented client)

`internal/sodax` reads the Hedera token list (`GET /v2/be/config/all`), classifies tokens as stock / stable / native / crypto, and requests exact-input swap quotes (`POST /v1/swaps/quote`, both legs on Hedera). Auth is the `x-api-key` header from `SODAX_API`. Errors map to `ErrNoPath`, `ErrSolver`, `ErrRateLimited`, `ErrBadRequest` and `ErrUnexpected`.

## Market data

| Integration | Purpose | Status |
|---|---|---|
| Hyperliquid `info` API | all h-token prices (crypto `allMids`, stocks `xyz:*`), perp funding / OI | Used |
| Hyperliquid WebSocket | live NAV and holdings on Herdr Invest (browser) | Used |
| Binance public API | crypto candles, funding | Used |

## News

RSS (CoinDesk, Cointelegraph, The Block, Yahoo Finance per ticker) and SEC EDGAR 8-K are used. Finnhub, Tavily, CryptoPanic, GDELT, Alpha Vantage are optional.

## AI / models

| Integration | Purpose | Status |
|---|---|---|
| OpenAI-compatible (Groq, OpenRouter, vLLM, Ollama...) / Anthropic | committee, chat, compiler | Used (one of) |
| Embeddings (Ollama or OpenAI-compatible) | lessons similarity | Optional (full-text fallback) |
| Hugging Face Kronos weights | forecast | Used |

## Infra and notifications

Postgres + pgvector, Redis, Caddy, optional Ollama. Telegram Bot API (alerts, approve/reject, `/pause`) is optional.
