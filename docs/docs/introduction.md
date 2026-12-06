---
sidebar_position: 1
slug: /
title: Introduction
id: introduction
---

# Herdr

Herdr is an AI-powered trading desk for independent hedge fund managers. Investors' money sits in a Hedera vault the AI can trade but never withdraw, and every decision is recorded on-chain.

- **Network:** Hedera testnet (chain 296).
- **Status:** early development. See [Implementation status](protocol/status.md) and [Limitations](protocol/limitations.md).

## Two products

| | Desk | Herdr Invest |
|---|---|---|
| Who | fund manager | investors |
| Where | private, self-hosted (one command install) | static site hosted by the fund's manager, one fund per portal, no backend |
| What | AI committee, manager orders, risk gate, approvals, kill switch, vault screen, investor allowlist | live NAV, HCS decision feed, faucet, deposit (allowlisted wallets) / redeem / emergency exit |
| Talks to | its own services + Hedera | Hedera (JSON-RPC + mirror node), public Hyperliquid prices for live NAV |

```mermaid
flowchart LR
  M["Fund manager"] --> D["Desk (private, self-hosted)"]
  D -- "trade, settle, createFund" --> C["Hedera testnet<br/>vault, oracle, venue"]
  D -- "decision / trade / settle / px" --> H[("HCS topics")]
  I["Investor"] --> V["Herdr Invest (static site)"]
  V -- "deposit, redeem, exit" --> C
  V -- "mirror node reads" --> H
```

## How Herdr replaces the missing trust

| Normally done by | Herdr |
|---|---|
| Custodian | `FundVault`: no function moves assets out; investors always have an in-kind emergency exit |
| Fund administrator | permissionless `settle()` computes NAV from oracle prices |
| Auditor / reporting | every decision, trade, settle and price on HCS |
| Investment team | AI committee: analysts, bull vs bear, trader, risk team, PM |
| Compliance / risk | deterministic risk gate + human approvals, on-chain caps, asset allowlist and investor allowlist |

## Where to start

- New to the idea: [Problem and pitch](protocol/problem-and-pitch.md), then [Architecture](protocol/architecture.md).
- Want to run it: [Running locally](development/running-locally.md) and [Onboarding](products/onboarding.md).
- Auditing safety: [Trust model](protocol/trust-model.md), [Limitations](protocol/limitations.md), [FundVault](contracts/fund-vault.md), [Risk gate](ai/risk-gate.md).
