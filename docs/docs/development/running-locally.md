---
sidebar_position: 1
title: Running Locally
---

# Running Locally

This page starts the full Herdr Desk stack on your machine: the Desk dashboard, the four Go services, the Kronos forecast service, Postgres and Redis. Herdr Invest, the landing site and these docs run separately; see [Run the other apps](#run-the-other-apps).

## Prerequisites

| Needed for | Tool |
|---|---|
| Running the stack | Docker with Compose v2 |
| Building images | a few GB of free disk (the forecast image carries PyTorch) |
| Go tests and checks | Go 1.26 |
| Web, Invest, landing, docs | [bun](https://bun.sh) |
| Native forecast (optional) | [uv](https://docs.astral.sh/uv/) and Python 3.12 |
| Contract tests (optional) | [Foundry](https://getfoundry.sh) |

## One-command install

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
```

The script (`install.sh` in the repo):

1. checks for git, Docker and Compose v2;
2. clones the repo into `./herdr`, or pulls if it is already there;
3. writes `.env` from `.env.example`, asks for your Hedera testnet key (hidden input, leave blank to add later) and generates a random `POSTGRES_PASSWORD`;
4. detects an NVIDIA GPU (`nvidia-smi` plus the NVIDIA runtime in `docker info`) and, if found, starts Kronos on CUDA (see [Kronos on a GPU](#kronos-on-a-gpu));
5. builds and starts the stack, waits for the orchestrator, and prints the setup URL and the one-time setup code.

Overrides: `HERDR_DIR` (target folder), `HERDR_REPO` (fork URL), `HERDR_GATEWAY_PORT`, and `HEDERA_TESTNET_OPERATOR_KEY` (skips the prompt). The script is safe to re-run; an existing `.env` is kept.

## Quick start (by hand)

```bash
git clone https://github.com/snehendu098/herdr && cd herdr
cp .env.example .env   # every key is optional
make up                # build and start the stack in the background
```

Open **http://localhost:8000**. The gateway publishes `HERDR_GATEWAY_PORT`, which defaults to 8000. To use another port:

```bash
HERDR_GATEWAY_PORT=8001 make up
```

`make down` stops the stack. `make logs` follows all service logs.

## First run

1. Find the one-time setup code in the Orchestrator log:

   ```bash
   docker compose -f deploy/docker-compose.yml logs orchestrator | grep "setup code"
   ```

   The log line points at `http://localhost:8000/setup`. If you changed `HERDR_GATEWAY_PORT`, use that port instead.
2. Enter the setup code and choose a passphrase of at least 8 characters. It is stored as an argon2id hash.
3. Complete the setup wizard: passphrase, wallet, connections, AI model, forecast, risk limits, watchlist and **Fund**. The Fund step deploys the fund's vault and registers the agent's HCS identity; it needs `HEDERA_TESTNET_OPERATOR_KEY`. See [Onboarding](../products/onboarding.md).
4. The desk starts in **paper** mode. Switching to live needs a typed `GO LIVE` confirmation.

The committee and chat need an LLM connection. Add one in the wizard or in Settings. With `GROQ_API_KEY` set in `.env`, the first boot seeds a Groq connection for you.

## What starts

```mermaid
flowchart LR
  U["Browser :8000"] --> CD["caddy"]
  CD -- "forward_auth /auth/check" --> OR
  CD -- "/ (static dashboard)" --> WEB["web export"]
  CD -- "/api/orchestrator/*" --> OR["orchestrator :8081"]
  CD -- "/api/marketdata/*" --> MD["marketdata :8082"]
  CD -- "/api/strategy/*" --> SE["strategy :8083"]
  CD -- "/api/executor/*" --> EX["executor :8084, MCP :8085"]
  OR --> FC["forecast :8090"]
  SE -- "docker socket" --> PS["pysandbox containers"]
  OR --- PG[("postgres")]
  EX --- PG
  MD --- RD[("redis")]
  OR --- RD
  KG["keygen"] -. "master key + mcp token" .-> OR
  KG -.-> EX
```

| Service | Port | Role |
|---|---|---|
| `caddy` | 8000 (host) | gateway, serves the dashboard, protects `/api/*` with `forward_auth` |
| `orchestrator` | 8081 | chat, committee, auth, LLM gateway, HCS relay |
| `marketdata` | 8082 | prices, news, price bot |
| `strategy` | 8083 | monitors, strategies, backtests, scheduler |
| `executor` | 8084, 8085 | risk gate, approvals, vault trades; 8085 is the MCP server |
| `forecast` | 8090 | Kronos forecast |
| `keygen` | none | writes the master key and MCP token once, then exits |
| `postgres`, `redis` | internal | state and ticks |
| `pysandbox` | none | build-only: produces the `herdr-pysandbox` image, then exits |

Only the gateway is published to the host. The other ports exist on the compose network.

## Check it works

The health routes are public through the gateway:

```bash
for s in orchestrator marketdata strategy executor; do curl -s localhost:8000/api/$s/health; echo; done
```

Each returns `{"service": "...", "status": "ok", "checks": {"postgres": "ok", "redis": "ok"}}`. A `503` with `degraded` names the failing dependency. The forecast service reports health inside the compose network and can take about a minute to start.

## Configuration

Copy `.env.example` to `.env`. Services read it through `env_file`. To override a value for one run, set it in your shell, as with `HERDR_GATEWAY_PORT` above.

| Variable | Default | Purpose |
|---|---|---|
| `HERDR_GATEWAY_PORT` | `8000` | host port for the gateway |
| `HERDR_NETWORK` | `testnet` | Hedera network the services use |
| `POSTGRES_PASSWORD` | `herdr` | database password |
| `HEDERA_TESTNET_OPERATOR_KEY` | none | operator key; enables the price bot and the fund desk (live trades, settle) |
| `HEDERA_TESTNET_RPC` | Hashio testnet | RPC override |
| `GROQ_API_KEY` | none | seeds a Groq LLM connection on first boot only |
| `PAPER_BALANCE_USD` | `10000` | starting paper balance |
| `MARKET_ASSETS`, `STOCK_ASSETS` | `HBAR,BTC,ETH` and `NVDA,AAPL,TSLA,SPY` | watchlists |
| `DEBATE_ROUNDS` | `2` | committee debate rounds |
| `FORECAST_P_UP_THRESHOLD` | `0.70` | forecast filter threshold |
| `FORECAST_URL`, `FORECAST_API_TOKEN` | in-stack service, none | point at another forecast service |
| `FORECAST_WATCHLIST`, `FORECAST_TF`, `FORECAST_REFRESH_INTERVAL` | `HBAR,BTC,ETH`, `1h`, `60` | precomputed forecasts |
| `EMBED_BASE_URL`, `EMBED_API_KEY`, `EMBED_MODEL` | none | embeddings for lessons (full-text search is the fallback) |
| `SODAX_API` | none | SODAX key for stock quotes |
| `HERDR_WEB_MOCKS` | `0` | `1` builds the dashboard with mock API data |

Without `HEDERA_TESTNET_OPERATOR_KEY` the executor logs `fund desk disabled` and the price bot answers `503 pricebot_disabled`. Paper trading, chat and the committee still work. The operator account needs testnet HBAR for gas. The compose stack mounts `contracts/deployments/testnet.json` for contract addresses.

## Optional profiles

```bash
# Local LLM. In Settings use base URL http://ollama:11434/v1 and no API key.
docker compose -f deploy/docker-compose.yml --profile ollama up -d

# Kronos on the host (Apple MPS or local CUDA). Point FORECAST_URL at host.docker.internal:8090.
make forecast-native
```

## Kronos on a GPU

Kronos runs on CPU by default. On a server with an NVIDIA GPU it runs on CUDA, which makes forecasts much faster and lets you sample more paths.

1. Install the NVIDIA driver and the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/latest/install-guide.html), then restart Docker.
2. Check that containers can see the GPU:

   ```bash
   docker run --rm --gpus all nvidia/cuda:12.4.1-base-ubuntu22.04 nvidia-smi
   ```

3. Start the stack with the `gpu` profile. It builds `forecast/Dockerfile.gpu` and swaps the CPU service for `forecast-gpu`, which takes over the `forecast` hostname, so nothing else changes:

   ```bash
   docker compose -f deploy/docker-compose.yml --profile gpu up -d --build --scale forecast=0
   ```

   The one-command install does this for you when it finds a GPU.
4. Confirm Kronos loaded on CUDA:

   ```bash
   docker compose -f deploy/docker-compose.yml logs forecast-gpu | grep "loaded"   # ... on cuda
   docker compose -f deploy/docker-compose.yml exec forecast-gpu \
     python -c "import urllib.request; print(urllib.request.urlopen('http://localhost:8090/health').read().decode())"
   ```

   `/health` reports `"device": "cuda"`.

With GPU headroom you can raise the sampling in `.env`, then restart `forecast-gpu`:

| Variable | Default | Effect |
|---|---|---|
| `FORECAST_DEFAULT_PATHS` | `30` | sampled price paths per forecast; more paths give a steadier `p_up` and range |
| `FORECAST_MAX_CONTEXT` | `256` | candles of history the model sees |
| `FORECAST_WATCHLIST` | `HBAR,BTC,ETH` | assets forecast in the background |
| `FORECAST_REFRESH_INTERVAL` | `60` | seconds between background refreshes |

On a Mac, run Kronos natively on Apple MPS with `make forecast-native` and point `FORECAST_URL` at `http://host.docker.internal:8090`.

## Run the other apps

Each app has its own directory and fixed dev port.

| App | Directory | Command | URL |
|---|---|---|---|
| Desk dashboard (hot reload) | `web/` | `bun install && bun run dev` | http://localhost:3000 |
| Desk dashboard (mock data) | `web/` | `bun run dev:mocks` | http://localhost:3000 |
| Herdr Invest | `invest/` | `bun install && bun run dev` | http://localhost:3102 |
| Invest (mock data) | `invest/` | `bun run dev:mocks` | http://localhost:3102 |
| Landing | `landing/` | `bun install && bun run dev` | http://localhost:3108 |
| Docs | `docs/` | `bun install && bun run start` | http://localhost:3109 |

- The web dev server proxies `/api/*` to the running stack. It uses `HERDR_BACKEND_URL`, default `http://localhost:8000`, so start the stack first or use `dev:mocks`.
- Herdr Invest reads Hedera directly (JSON-RPC and mirror node) and needs MetaMask on chain 296 for transactions. Contract addresses come from `invest/src/config/deployments.json`.
- The landing site links to the docs through `NEXT_PUBLIC_DOCS_URL`; "Run the desk" and "Open Herdr Invest" open the guides there, since both apps are self-hosted per fund.

## Tests and checks

| Command | Runs |
|---|---|
| `make check` | gofmt, `go vet`, the wallet import check, and all Go tests (tests need Docker for Postgres and Redis) |
| `make test-short` | unit tests only, no Docker |
| `cd web && bun run test` | dashboard unit tests; `bun run e2e` runs Playwright |
| `cd forecast && uv run pytest` | forecast tests |
| `cd contracts && forge test` | contract tests; needs OpenZeppelin and forge-std installed under `contracts/lib` |

## Stop and reset

```bash
make down                                              # stop, keep data
docker compose -f deploy/docker-compose.yml down -v    # stop and delete volumes
```

`down -v` removes Postgres data and the `herdr-keys` volume. Secrets stored in the database, such as LLM keys, cannot be decrypted without the old master key, so a reset means running setup again.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Port already in use | set `HERDR_GATEWAY_PORT` to a free port |
| Cannot find the setup code | the log line is a warning from `orchestrator`; run the `logs orchestrator` command above after the container has started |
| `/api/...` returns 401 | sign in first; every `/api` route except auth and health goes through `forward_auth` |
| Chat or committee says no model | add an LLM connection in Settings and map the `quick` and `deep` roles |
| Forecast missing or slow | the forecast service starts slowly; the orchestrator then filters or falls back to ATR stops. Check `docker compose ... logs forecast` |
| `wrong hedera network` when saving an RPC | the RPC chain id does not match `HERDR_NETWORK` |
| Strategy service cannot start sandboxes | it needs `/var/run/docker.sock`; this is root-equivalent on the host, so run it only on a machine you trust |
