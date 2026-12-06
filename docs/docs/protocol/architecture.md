---
sidebar_position: 2
title: Architecture
---

# Architecture


Three pieces: the private [Desk](../products/desk.md), the [contracts](../contracts/overview.md) on Hedera testnet, and the public [Herdr Invest](../products/herdr-invest.md) site. HCS ties them together.

## System diagram

```mermaid
flowchart LR
  subgraph Desk["Herdr Desk (manager, self-hosted)"]
    UI["Dashboard<br/>vault screen, chat, approvals"]
    ORC["Orchestrator<br/>AI committee"]
    MD["Market Data<br/>Hyperliquid, news, price bot"]
    FC["Forecast<br/>Kronos"]
    SE["Strategy Engine<br/>monitors, scheduler"]
    EX["Executor<br/>risk gate, operator key"]
    DB[("Postgres + Redis")]
    UI --> ORC
    UI --> EX
    SE -- "wake events" --> ORC
    ORC --> MD
    ORC --> FC
    ORC -- propose --> EX
    MD --- DB
    SE --- DB
    EX --- DB
    ORC --- DB
  end

  subgraph Chain["Hedera testnet (chain 296)"]
    OR["PriceOracle"]
    VE["HerdrVenue"]
    FV["FundVault"]
    FF["FundFactory"]
    FA["Faucet"]
    HT["h-tokens ERC-20"]
    HCS[("HCS topics<br/>decisions, prices, profile")]
    FF -- creates --> FV
    FV -- trade --> VE
    VE -- "burn / mint" --> HT
    VE -- "fresh price" --> OR
    FV -- "fresh price" --> OR
    FA -- "mint hUSDC" --> HT
  end

  subgraph Invest["Herdr Invest (hosted per fund, static)"]
    INV["Fund list or single fund,<br/>live NAV, MetaMask actions"]
  end

  HL["Hyperliquid API"] --> MD
  MD -- "setPrices every 5 min + before trade / settle" --> OR
  MD -- "price log" --> HCS
  EX -- "trade / settle" --> FV
  EX -- createFund --> FF
  ORC -- "decision log via relay" --> HCS
  INV -- "JSON-RPC: deposit, redeem, exit, settle, drip" --> FV
  INV -- "JSON-RPC: drip" --> FA
  INV -- "mirror node: read" --> HCS
  HL -- "live NAV (WebSocket)" --> INV
```

## Flows

| Flow | Path |
|---|---|
| **Create fund** | Vault page **New fund** or setup wizard, identity (HCS-14 UAID, decisions + profile topics), `FundFactory.createFund(...)`, vault address + registry entry |
| **Invite** | manager adds the investor's wallet in the Vault page Investors panel, `vault.setInvestor(wallet, true)` |
| **Invest** | `Faucet.drip()`, `hUSDC.approve`, `vault.requestDeposit` (allowlisted wallets only), `settle()`, shares minted at NAV |
| **AI trade** | trigger, snapshot + Kronos, committee, risk gate, price bot posts the traded token's price, `vault.trade(...)`, venue burns / mints, HCS `decision` + `trade` |
| **Manager order** | chat order card (no committee), manager clicks Execute, risk gate without the AI-only checks (or skipped by the manager), `vault.trade(...)`, HCS `trade` |
| **Redeem** | `requestRedeem(shares)`, `settle()` pays hUSDC at NAV (vault sells a pro-rata slice if cash is short) |
| **Emergency exit** | `emergencyExit(shares)`, in-kind pro-rata of every holding; no price needed; works when paused |
| **Verify** | Invest reads the HCS feed from the mirror node and links every tx to HashScan |

### AI trade, step by step

```mermaid
sequenceDiagram
  participant T as Trigger
  participant O as Orchestrator
  participant F as Forecast (Kronos)
  participant X as Executor (risk gate)
  participant P as Price bot
  participant R as PriceOracle
  participant V as FundVault
  participant H as HCS
  T->>O: chat / manual / monitor / schedule
  O->>O: snapshot (prices, news, holdings, mandate)
  O->>F: forecast
  F-->>O: p_up
  O->>O: committee debate, PM verdict
  O->>X: propose(action)
  X->>X: risk gate
  X->>P: sync traded token price
  P->>R: setPrices
  X->>V: trade(in, out, amountIn, minOut, decisionId)
  O-->>H: decision (relay)
  X-->>H: trade
```

## Modes

| Mode | Execution | On-chain |
|---|---|---|
| Paper | simulated fills | nothing (decisions still logged locally) |
| Testnet-live | `FundVault.trade` via HerdrVenue | trades, prices, HCS logs |

See [Trust model](trust-model.md) for the boundaries between these pieces.
