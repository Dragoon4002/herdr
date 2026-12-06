# Herdr

An AI trading desk for independent fund managers, on Hedera testnet. Investors' money sits in a vault the AI can trade but never withdraw, and every decision is recorded on HCS.

**Track:** Smartest DeFi Agent (Hedera). **Network:** Hedera testnet (chain 296).

- Demo video: _TODO link (5 min or less)_
- Herdr Invest (investor site): _TODO link_
- Docs: `docs/` (Docusaurus), start at [Overview](docs/docs/protocol/problem-and-pitch.md)

## The problem

Small funds cannot afford a custodian, an administrator and an auditor. Investors cannot check that the money is safe, that NAV is honest, or why a trade was made. An AI that moves money makes this worse, because it is one more thing to take on faith.

## What it does

| | Desk (manager) | Herdr Invest (investor) |
|---|---|---|
| Runs | private, self-hosted (`docker compose`) | static site, no backend |
| Does | AI committee, risk gate, approvals, kill switch, paper trading, backtests, fund screen | browse funds, live NAV, read the decision feed, deposit, redeem, emergency exit |
| Talks to | its own services and Hedera | Hedera only (JSON-RPC and mirror node) |

```mermaid
flowchart LR
  M["Manager"] --> D["Desk"]
  D -- "propose" --> RG["Risk gate (deterministic, no LLM)"]
  RG -- "executor key: trade only" --> V["FundVault"]
  V -- "fixed venue" --> VE["HerdrVenue"]
  VE -- "freshPrice" --> OR["PriceOracle"]
  D -- "decision, trade, settle, price" --> H[("HCS topics")]
  I["Investor"] -- "deposit, redeem, exit" --> V
  I -- "verify" --> H
```

## How the agent decides

Each run builds a snapshot (prices, news, indicators, the fund's holdings and mandate), then:

1. **Forecast filter.** A Kronos forecast must give `p_up` at or above 0.70, or the run stops and is logged as skipped. Manual runs skip this.
2. **Analysts** (parallel): technical, news and sentiment, fund, derivatives, plus a panel of investor-style lenses for stocks.
3. **Bull vs bear** debate for 2 rounds.
4. **Trader** proposes action, asset, size, stop and target.
5. **Risk team** (aggressive, neutral, conservative) votes.
6. **Portfolio manager** gives the verdict and a short investor-facing summary.
7. **Risk gate** (code, no LLM) allows, denies or asks for human approval. Allowed trades call `FundVault.trade`.
8. The decision, trade and prices go to HCS. The debate hash is included so the transcript can be checked.

The model only proposes. It holds no key and cannot change limits. Details: [AI committee](docs/docs/ai/committee.md), [Risk gate](docs/docs/ai/risk-gate.md).

## Guardrails

- **On-chain:** `FundVault` has no function that moves assets to the manager or executor. The executor can only call `trade`: allowlisted tokens, at most 20% of NAV per trade, fixed venue, output to the vault. Investors can always leave with `emergencyExit` (in-kind, needs no price, works while paused).
- **Off-chain:** risk gate checks (stale price, per-trade and daily caps, drawdown, slippage, oracle deviation, cooldown), human approvals above a size threshold, kill switch, per-day LLM token budget.
- **Audit:** every decision, trade, settle and price is published to HCS. The agent has an HCS-14 identity with an HCS-11 profile.

## Hedera services used

| Service | Use |
|---|---|
| EVM smart contracts | `FundFactory`, `FundVault`, `PriceOracle`, `HerdrVenue`, `Faucet`, `HToken` |
| Consensus Service (HCS) | decision, trade, settle and price topics per fund |
| HCS-14 and HCS-11 | agent identity (UAID) and profile |
| Mirror node | Invest reads the HCS feed and fund history |
| JSON-RPC (Hashio) | contract reads and writes |

## Deployed (Hedera testnet)

| Contract | Address |
|---|---|
| PriceOracle | [`0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a`](https://hashscan.io/testnet/contract/0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a) |
| HerdrVenue | [`0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e`](https://hashscan.io/testnet/contract/0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e) |
| FundFactory | [`0x7ba7afa4908bd2FD84F8341BB973D8021154428b`](https://hashscan.io/testnet/contract/0x7ba7afa4908bd2FD84F8341BB973D8021154428b) |
| Faucet | [`0xA0C18967E4c7148e2af16eacD9e374f863036542`](https://hashscan.io/testnet/contract/0xA0C18967E4c7148e2af16eacD9e374f863036542) |
| Prices topic | [`0.0.11761578`](https://hashscan.io/testnet/topic/0.0.11761578) |

Demo fund "Herdr Alpha" vault: [`0x3f4b1f86c81e415d2206296bf16e2b0d563f9afe`](https://hashscan.io/testnet/contract/0x3f4b1f86c81e415d2206296bf16e2b0d563f9afe). _TODO: add a decision topic link and one matched example (HCS decision message, then the `Traded` event with the same `decisionId`)._

## Honest limits

This is a testnet build. Read [Limitations](docs/docs/protocol/limitations.md) for the full list. The main ones:

- **Synthetic tokens.** h-tokens have no cap and no backing. The faucet and the venue mint on demand, so balances and NAV carry no value.
- **The venue is not a market.** `HerdrVenue` burns the input token and mints the output at the oracle price minus 10 bps. There is no liquidity, slippage or MEV, so performance follows oracle prices. Real tokenized stocks and DEX liquidity exist only on mainnet.
- **Oracle trust.** One poster posts every price (Hyperliquid). A 10% per-post jump guard and a 30 minute staleness limit apply. The owner's `forcePrices` skips the jump guard.
- **Key concentration.** The deployer and the desk operator key hold several roles.
- **No on-chain cumulative trade cap.** Daily limits are enforced off-chain by the risk gate. The desk kill switch stops the risk gate and does not call `FundVault.setPaused`.

## Run

Requires Docker with Compose v2.

```bash
cp .env.example .env   # every key is optional
make up                # http://localhost:8000
```

On first boot the orchestrator logs a one-time setup code, then open `/setup` and follow the wizard. The desk starts in **paper** mode. Switching to live testnet needs a typed `GO LIVE`. Live trades and settle need `HEDERA_TESTNET_OPERATOR_KEY` with testnet HBAR. The committee needs an LLM connection (Settings, or `GROQ_API_KEY` in `.env`). Full steps: [Running locally](docs/docs/development/running-locally.md).

Optional profiles: `ollama` (local LLM), `gpu` (Kronos on CUDA).

## Develop

```bash
make check             # gofmt, go vet, wallet import check, tests (needs Docker for Postgres/Redis)
make test-short        # unit tests only
cd contracts && forge test
```

## Repo layout

| Path | What |
|---|---|
| `contracts/` | Solidity (Foundry): vault, factory, oracle, venue, faucet, tests, deploy script |
| `cmd/`, `internal/` | Go services: executor (risk gate, approvals, vault trades), orchestrator (committee, chat, HCS relay), marketdata, strategy (backtests, monitors) |
| `forecast/` | Kronos forecast service (Python) |
| `web/` | Desk dashboard |
| `invest/` | Herdr Invest, static site |
| `landing/` | marketing site |
| `docs/` | documentation site |

## Docs

```bash
cd docs && bun install && bun run start   # http://localhost:3109
```

## Deploy Invest

Herdr Invest (`invest/`) is a static Next.js export with no backend. It reads Hedera and writes through MetaMask. Contract addresses come from `invest/src/config/deployments.json`.

```bash
cd invest && bun install && bun run build   # static site in invest/out
```

On Vercel: import the repo, set Root Directory to `invest`, framework Next.js, then deploy.

## Roadmap

Mainnet venues (SaucerSwap, SODAX), separate keys for oracle, executor and manager, multiple price posters, a delay on `forcePrices` and `setExecutor`, on-chain loss or daily caps, and a CLI plus agent skills for operating the desk. See [Roadmap](docs/docs/protocol/roadmap.md).
