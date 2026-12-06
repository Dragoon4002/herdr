# Herdr

A self-hosted AI trading desk for small hedge funds, on Hedera testnet. An AI committee proposes, a deterministic risk gate decides, investors' money sits in a vault the AI can trade but never withdraw, and every decision is recorded on HCS. Each fund runs its own stack and its own invite-only investor portal.

**Track:** Smartest DeFi Agent (Hedera). **Network:** Hedera testnet (chain 296).

- Demo video: _TODO link (5 min or less)_
- Herdr Invest (investor site): _TODO link_
- Docs: `docs/` (Docusaurus), start at [Overview](docs/docs/protocol/problem-and-pitch.md)

## The problem

Small funds cannot afford a custodian, an administrator and an auditor. Investors cannot check that the money is safe, that NAV is honest, or why a trade was made. An AI that moves money makes this worse, because it is one more thing to take on faith.

## What it does

| | Desk (manager) | Herdr Invest (investor) |
|---|---|---|
| Runs | private, self-hosted (`docker compose`) | static site hosted by the fund's manager, one fund per portal, no backend |
| Does | AI committee, chat with manager orders, Kronos forecasts, strategies and backtests, risk gate, approvals, kill switch, fund creation, investor allowlist | live NAV, decision feed linked to HashScan, faucet, deposit (allowlisted wallets only), redeem, emergency exit |
| Talks to | its own services and Hedera | Hedera (JSON-RPC and mirror node), Hyperliquid for live prices |

## Architecture

```mermaid
flowchart LR
  subgraph Bench["Desk: self-hosted by the manager (docker compose)"]
    UI["Desk web app"] --> ORC["Orchestrator: chat, AI committee"]
    ORC --> FC["Kronos forecast (CPU or GPU)"]
    ORC --> MD["Market data + pricebot"]
    ORC --> ST["Strategies: rules, backtests, monitors"]
    ORC -- "proposals" --> EX["Executor: risk gate, only key holder"]
    ST -- "rule fires" --> EX
  end
  HL["Hyperliquid prices"] --> MD
  MD -- "post prices" --> OR["PriceOracle"]
  EX -- "trade" --> V["FundVault (per fund)"]
  V --> VE["HerdrVenue"] --> OR
  EX -- "verdicts, trades, settles" --> H[("HCS decisions topic")]
  subgraph Portal["Herdr Invest: one portal per fund, no backend"]
    INV["Investor (MetaMask)"]
  end
  INV -- "deposit if allowlisted, redeem, exit" --> V
  INV -- "verify decisions" --> H
  HL -- "live NAV" --> INV
```

- **The AI only proposes.** The executor signs, and only after the deterministic risk gate passes, or when the manager overrides it for a manual order.
- **The vault is the custodian.** It trades but cannot withdraw. Investors deposit only if allowlisted and can always redeem or exit.
- **Hedera is the audit trail.** Every decision, trade and settle goes to the fund's HCS topic, and the portal reads it straight from the mirror node.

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

The model only proposes. It holds no key and cannot change limits.

**Manager orders.** A direct instruction in chat ("buy $200 of hNVDA") skips the committee, since managers often have outside alpha, and produces an order card. **Execute** sends it through the risk gate as a human order (the AI-only forecast filter and cooldown do not apply); **Execute without risk checks** is a human-only override that goes straight to the vault, where the on-chain 20%-of-NAV cap still applies.

**Strategies.** Plain English is compiled into rules, backtested, and watched live; when a rule fires it proposes through the same gate. Details: [AI committee](docs/docs/ai/committee.md), [Risk gate](docs/docs/ai/risk-gate.md).

## Guardrails

- **Invite-only:** each vault keeps an on-chain investor allowlist managed from the desk (Vault → Investors). Only approved wallets can deposit; redeem and emergency exit stay open to every holder.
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

## Why our own markets on testnet

The real venues Herdr is built for don't exist on Hedera testnet:
- Tokenized stocks (NVDA, AAPL, TSLA, SPY and the rest, through SODAX) are only on Hedera mainnet.
- Testnet DEX pools are thin and don't follow real prices.

The track is judged on testnet, and a committee that debates real markets needs real prices. So we deployed our own testnet market:
- **h-tokens:** hUSDC, hHBAR, hBTC, hETH, hSOL, hNVDA, hAAPL, hTSLA, hMSFT, hGOOGL, hAMZN, hSP500 and hNDX.
- **`PriceOracle`:** fed with live Hyperliquid prices by our pricebot.
- **`HerdrVenue`:** fills every trade at the oracle price.

This gives the agent the same trade surface it will have on mainnet: crypto and stocks against a USD stable, at real prices, with every fill on-chain and verifiable.

The executor already has venue adapters for SaucerSwap and SODAX (`internal/executor/venues`). Moving to mainnet means pointing the fund at those venues instead of `HerdrVenue`; the agent, risk gate, vault and HCS logging stay the same.

## Deployed (Hedera testnet)

| Contract | Address |
|---|---|
| PriceOracle | [`0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a`](https://hashscan.io/testnet/contract/0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a) |
| HerdrVenue | [`0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e`](https://hashscan.io/testnet/contract/0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e) |
| FundFactory | [`0xb243221408869b66646bF3d44B6405CC3135a676`](https://hashscan.io/testnet/contract/0xb243221408869b66646bF3d44B6405CC3135a676) |
| Faucet | [`0xA0C18967E4c7148e2af16eacD9e374f863036542`](https://hashscan.io/testnet/contract/0xA0C18967E4c7148e2af16eacD9e374f863036542) |
| Prices topic | [`0.0.11761578`](https://hashscan.io/testnet/topic/0.0.11761578) |

Demo fund "Herdr Alpha": vault [`0x504aBbf15A72dafDc553Ae73FC4edec5B199F3DA`](https://hashscan.io/testnet/contract/0x504aBbf15A72dafDc553Ae73FC4edec5B199F3DA), decisions topic [`0.0.11761599`](https://hashscan.io/testnet/topic/0.0.11761599).

## Honest limits

This is a testnet build. Read [Limitations](docs/docs/protocol/limitations.md) for the full list. The main ones:

- **Synthetic tokens.** h-tokens have no cap and no backing. The faucet and the venue mint on demand, so balances and NAV carry no value.
- **The venue is not a market.** `HerdrVenue` burns the input token and mints the output at the oracle price minus 10 bps. There is no liquidity, slippage or MEV, so performance follows oracle prices. Real tokenized stocks and DEX liquidity exist only on mainnet.
- **Oracle trust.** One poster posts every price (Hyperliquid). A 10% per-post jump guard and a 30 minute staleness limit apply. The owner's `forcePrices` skips the jump guard.
- **Key concentration.** The deployer and the desk operator key hold several roles.
- **No on-chain cumulative trade cap.** Daily limits are enforced off-chain by the risk gate. The desk kill switch stops the risk gate and does not call `FundVault.setPaused`.

## Setup

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
```

1. The installer asks for a Hedera testnet ECDSA key ([portal.hedera.com](https://portal.hedera.com), funded with test HBAR), uses the GPU for Kronos when there is one, starts the stack and prints a setup code.
2. Open http://localhost:8000/setup and walk the wizard: passphrase, AI model, wallet, risk limits, watchlist, **Fund** (deploys your vault and registers the agent on HCS).
3. Invite investors in **Vault → Investors**, then host your investor portal with `NEXT_PUBLIC_FUND_ADDRESS` set to your vault.

Full guides:
- [Run the desk](docs/docs/guides/run-the-desk.md): install, setup, inviting investors, trading with the AI
- [Use Herdr Invest](docs/docs/guides/use-herdr-invest.md): investors' guide, plus hosting the portal
- [Running locally](docs/docs/development/running-locally.md): manual setup, configuration, Kronos on a GPU, troubleshooting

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

```bash
cd invest && echo "NEXT_PUBLIC_FUND_ADDRESS=0xYourVault" > .env.local && bun install && bun run build   # static site in invest/out
```

Upload `invest/out` to any static host. Details: [Use Herdr Invest](docs/docs/guides/use-herdr-invest.md#for-managers-host-your-portal).

## Roadmap

Mainnet venues (SaucerSwap, SODAX), separate keys for oracle, executor and manager, multiple price posters, a delay on `forcePrices` and `setExecutor`, on-chain loss or daily caps, and a CLI plus agent skills for operating the desk. See [Roadmap](docs/docs/protocol/roadmap.md).
