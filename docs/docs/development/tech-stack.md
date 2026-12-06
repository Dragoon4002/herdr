---
sidebar_position: 1
title: Tech Stack
---

# Tech Stack

Backend in **Go** (one module); Python only for Kronos; Solidity for contracts; TypeScript only for the two web UIs. Both web UIs are static, so no TypeScript HTTP server is needed.

## Desk services

| Service | Lang | Key libraries |
|---|---|---|
| Orchestrator | Go | Google ADK Go, MCP Go SDK, `openai-go` + `anthropic-sdk-go` adapters |
| Market Data | Go | `net/http`, `go-redis`, plain Hyperliquid REST, `gofeed` (RSS), go-ethereum (price bot) |
| Strategy Engine | Go | `net/http`, `go-redis`, cron, hand-written indicators, Telegram Bot API |
| Executor | Go | go-ethereum (`abi`, signing, vault calls via JSON-RPC), `hiero-sdk-go/v2` (HCS), argon2 + AES-GCM |
| Forecast | Python 3.12 | FastAPI, PyTorch (CPU default, CUDA profile), Kronos vendored, `uv` |
| Dashboard | TypeScript | Next.js App Router, shadcn/ui, Tailwind, Motion + GSAP, TanStack Query, Lightweight Charts, Recharts |

## Hedera / chain

| Piece | Choice |
|---|---|
| Contracts | Solidity 0.8.24, OpenZeppelin, Foundry (forge tests, `Deploy.s.sol`) |
| HCS | `hiero-sdk-go/v2` (`internal/hcs`), mirror REST for reads |
| Identity | HCS-14 UAID computed in Go (`internal/identity`), HCS-11 profile |
| EVM calls | go-ethereum `ethclient` over Hashio testnet JSON-RPC |
| Herdr Invest | static Next.js export, MetaMask (EIP-1193), JSON-RPC + mirror node, no backend |

## Shared Go

`pgx` (hand-written SQL, no ORM or codegen) · `goose` migrations · `go-redis` · outbox events + LISTEN/NOTIFY · integer money type · `slog`.

## Infra (docker compose)

Postgres (pgvector, pg17) · Redis 7 · Caddy (one origin, serves the dashboard, `forward_auth` to `/auth/check`) · `keygen` (writes the master key file) · Python strategy sandbox · Kronos forecast service · optional `ollama` and `gpu` profiles.

## Security

- Login: argon2id passphrase hash, first-boot setup code, HttpOnly session cookie.
- Secrets: AES-256-GCM in Postgres with a master key file (`internal/vault`), never returned by APIs.
- Testnet operator key: env only, never logged.
