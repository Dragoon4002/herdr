---
sidebar_position: 1
title: Running Locally
---

# Running Locally

Requires Docker.

```bash
cp .env.example .env   # optional keys
make up                # builds and starts the stack
```

The gateway publishes `HERDR_GATEWAY_PORT` (default **8000**) and serves the Desk dashboard at `/`. On first visit the Orchestrator log prints a one-time setup code; follow [Onboarding](../products/onboarding.md).

```bash
curl localhost:8000/api/executor/health
```

```mermaid
flowchart LR
  U["Browser"] --> CD["Caddy (gateway)"]
  CD -- "forward_auth /auth/check" --> OR
  CD -- "/" --> WEB["Dashboard (static export)"]
  CD -- "/api/orchestrator/*" --> OR["orchestrator :8081"]
  CD -- "/api/marketdata/*" --> MD["marketdata :8082"]
  CD -- "/api/strategy/*" --> SE["strategy :8083"]
  CD -- "/api/executor/*" --> EX["executor :8084 (MCP :8085)"]
  OR --> FC["forecast :8090"]
  SE --> PS["pysandbox container"]
  OR --- PG[("Postgres + pgvector")]
  EX --- PG
  MD --- RD[("Redis")]
  OR --- RD
```

Compose services: `keygen`, `postgres`, `redis`, `orchestrator`, `marketdata`, `strategy`, `pysandbox` (build only), `executor`, `forecast`, `caddy`, plus the `ollama` and `gpu` (`forecast-gpu`) profiles. Herdr Invest and the landing site are not in compose; they deploy separately.

## Configuration

Select the network with `HERDR_NETWORK` (testnet by default). Common variables:

| Variable | Purpose |
|---|---|
| `POSTGRES_PASSWORD` | database password (defaults to `herdr`) |
| `HEDERA_TESTNET_OPERATOR_KEY` | operator ECDSA key; enables the price bot and live fund trades |
| `HEDERA_TESTNET_RPC` | testnet RPC override |
| `GROQ_API_KEY` | seeds a Groq LLM connection on first boot |
| `HERDR_GATEWAY_PORT` | host port for the gateway (default 8000) |
| `PAPER_BALANCE_USD` | starting paper balance (default 10000) |
| `FORECAST_*`, `EMBED_*`, `MARKET_ASSETS`, `STOCK_ASSETS` | forecast, embeddings and watchlists |
| `SODAX_API` | SODAX key for stock quotes |

## Optional profiles

```bash
docker compose -f deploy/docker-compose.yml --profile ollama up -d   # local LLM
docker compose -f deploy/docker-compose.yml --profile gpu up -d      # Kronos on CUDA
make forecast-native                                                 # run Kronos on the host
```

## Develop

| Target | Does |
|---|---|
| `make check` | gofmt, go vet, wallet import check, tests (tests need Docker) |
| `make test-short` | unit tests only |
| `make up` / `down` / `logs` | start, stop, follow the compose stack |

Other apps: `landing` runs on 3108, `invest` on 3102 (`bun run dev` in each), and these docs on 3109.
