# Herdr

**A self-hosted AI trading desk for small hedge funds, on Hedera.** An AI investment committee proposes, a deterministic risk gate decides, investors' money sits in a Hedera vault the AI can trade but never withdraw, and every decision is logged on Hedera for investors to verify.

Built for the Hedera track "Smartest DeFi Agent". Everything runs on **Hedera testnet** (chain 296).

## Why

A two-person fund can't afford an analyst team, a risk desk, a fund administrator or an auditor, so its investors take everything on faith. Putting an AI in charge of the money makes that worse. Herdr gives the fund that back office in one command, on its own server, with public proof of every decision.

| Normally done by | Herdr |
|---|---|
| Analyst team | AI committee: technical, news, on-chain and derivatives analysts, a bull vs bear debate, five investor "legends", a risk team and a portfolio manager |
| Forecasting | Kronos price model: probability up over 24h and a price range (CPU, or CUDA when there is a GPU) |
| Risk desk | deterministic risk gate (per-trade and daily caps, drawdown kill, cooldown, stale prices, oracle deviation, balance, slippage, approvals above a threshold, kill switch) |
| Custodian | `FundVault`: the manager and the AI can trade inside it, but no function moves assets out; investors always have an in-kind emergency exit |
| Fund administrator | permissionless `settle()` mints and burns shares at NAV from on-chain oracle prices |
| Auditor | every AI verdict, trade and settle published to the fund's HCS topic, readable by anyone on the mirror node |

## How it works

```
 manager ──► bench (web)  ──► orchestrator ──► committee (LLM agents) ──► verdict
                                   │                                         │
                                   ▼                                         ▼
                              marketdata ◄── Hyperliquid, news, funding   executor ──► risk gate ──► FundVault.trade
                                   │                                         │                        (Hedera EVM)
                              pricebot ──► PriceOracle (on-chain)            └──► HCS decisions topic
 investor ──► invest portal ──► Hedera JSON-RPC + mirror node (no backend)
```

- **The AI never holds a key.** Only the executor signs, and only after the risk gate passes (or the human overrides it on a manager order).
- **Committee path:** a trigger (strategy rule, scheduled check or "Run committee") gathers live data, the analysts report in parallel, bull and bear debate (max 2 rounds), the risk team sizes the trade and the portfolio manager issues a verdict. The human clicks Execute.
- **Manager orders:** "buy $200 of hNVDA" in chat skips the committee (managers have their own alpha) but still goes through the risk gate, with an explicit human-only "Execute without risk checks".
- **Strategies:** plain English → rules → backtest → live monitor that proposes trades through the same gate.
- **Invite-only funds:** the vault keeps an on-chain investor allowlist; only approved wallets can deposit, while redeem and exit stay open to every holder.

## Hedera usage

| Piece | What |
|---|---|
| Hedera EVM | `FundFactory`, `FundVault`, `HerdrVenue` (h-token pools), `PriceOracle`, `HToken`s, `Faucet` (Foundry, `contracts/`) |
| HCS | one decisions topic per fund (AI verdicts, trades, settles) and a shared prices topic |
| HCS-14 / HCS-11 | each fund's AI agent gets a UAID and a profile topic, linked from the executor account memo |
| Mirror node | investor portal reads NAV, holdings, decision feed and identity without any backend |
| h-tokens | hUSDC, hHBAR, hBTC, hETH, hSOL, hNVDA, hAAPL, hTSLA, hMSFT, hGOOGL, hAMZN, hSP500, hNDX, priced from live Hyperliquid marks (real tokenized stocks exist only on mainnet) |

Testnet addresses (`contracts/deployments/testnet.json`):

| Contract | Address |
|---|---|
| FundFactory | `0xb243221408869b66646bF3d44B6405CC3135a676` |
| PriceOracle | `0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a` |
| HerdrVenue | `0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e` |
| Faucet (hUSDC) | `0xA0C18967E4c7148e2af16eacD9e374f863036542` |
| Prices topic | `0.0.11761578` |
| Demo fund "Herdr Alpha" | vault `0x504aBbf15A72dafDc553Ae73FC4edec5B199F3DA`, decisions topic `0.0.11761599` |

## Repo

| Path | What |
|---|---|
| `cmd/`, `internal/` | Go services: orchestrator (ADK agents, chat, committee), marketdata (+ pricebot), strategy (rules, backtests, monitors), executor (risk gate, vault trades, HCS) |
| `forecast/` | Kronos forecasting service (Python) |
| `sandbox/` | network-less Python strategy runner |
| `web/` | the bench: the manager's desk (Next.js) |
| `invest/` | the investor portal, one per fund (static Next.js) |
| `landing/` | public landing page |
| `contracts/` | Solidity contracts and deploy scripts |
| `deploy/` | docker compose, Caddy |

## Run

One command (clones, writes `.env`, uses the GPU when present, starts the stack, prints the setup code):

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
```

Or by hand:

```bash
cp .env.example .env   # optional keys
make up                # http://localhost:8000
```

Requires Docker. Optional profiles: `ollama` (local LLM), `gpu` (forecasting on CUDA).

## Deploy a bench

1. Create an ECDSA account on [portal.hedera.com](https://portal.hedera.com) (testnet) and copy its hex private key. It becomes the bench's executor: it signs fund creation, vault trades and HCS logs, and pays testnet gas.
2. `cp .env.example .env`, set `HEDERA_TESTNET_OPERATOR_KEY`.
3. `make up`, then grab the setup code: `docker compose -f deploy/docker-compose.yml logs orchestrator | grep "setup code"`.
4. Open http://localhost:8000/setup (`HERDR_GATEWAY_PORT` changes the port) and walk the wizard: passphrase → AI model → wallet → risk → watchlist → **Fund**.
5. The Fund step registers the AI identity (HCS-14 UAID, decisions topic, HCS-11 profile topic, account memo) and deploys the vault through `FundFactory` with the executor key as manager and executor. The fund then shows up on Herdr Invest. More funds: Vault page → New fund.

Contracts are already on testnet (`contracts/deployments/testnet.json`). A vault change ships as a new factory over the same tokens/oracle/venue: `forge script contracts/script/DeployFactory.s.sol` (updates `factory` in the JSON; copy it to `invest/src/config/deployments.json`). `Deploy.s.sol` redeploys everything.

## Develop

```bash
make check             # gofmt, go vet, wallet import check, tests (needs Docker for Postgres/Redis)
make test-short        # unit tests only
```

## Deploy

Herdr Invest (`invest/`) is a static Next.js export with no backend; it reads Hedera and writes through MetaMask.

```bash
cd invest && bun install && bun run build   # static site in invest/out
```

On Vercel: import the repo, set Root Directory to `invest`, framework Next.js, then deploy. Contract addresses come from `invest/src/config/deployments.json`.

### Investor portal

Each fund owner self-hosts their own portal. Set `NEXT_PUBLIC_FUND_ADDRESS` (see `invest/.env.example`) to your vault and `/` opens that fund directly; the fund list and other funds are hidden. Vaults are invite-only: only allowlisted wallets can deposit, while redeem and emergency exit stay open to every holder. Manage the allowlist on the bench Vault page → Investors (each add/remove is a manager-signed vault tx with a HashScan link). Everyone else sees "This fund is invite-only".
