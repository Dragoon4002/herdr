---
sidebar_position: 1
title: Overview
---

# Overview

## Problem

- Small and independent funds cannot afford custodians, fund administrators and auditors.
- Without them, investors cannot verify that the money is safe, that NAV is honest, or why trades were made.
- AI trading makes trust harder: an opaque model moving investor money is one more thing to take on faith.

## Pitch

> Herdr is an AI-powered trading desk for independent hedge fund managers: investors' money sits in a Hedera vault the AI can trade but never withdraw, and every decision is recorded on-chain.

## Two sides

- **Manager** runs the private [Desk](../products/desk.md): AI committee, manager orders, risk gate, approvals, kill switch, vault screen, investor allowlist.
- **Investors** use [Herdr Invest](../products/herdr-invest.md): see live NAV, read the AI's decision feed, deposit (if allowlisted), redeem, exit.

```mermaid
flowchart TB
  subgraph before["Without Herdr"]
    direction LR
    a1["Manager"] -. "trust me" .-> a2["Investor"]
  end
  subgraph after["With Herdr"]
    direction LR
    b1["Manager + AI"] -- "trade only" --> b2["FundVault"]
    b2 -- "NAV, shares, in-kind exit" --> b3["Investor"]
    b1 -- "every decision" --> b4[("HCS log")]
    b4 -- "verify" --> b3
  end
```

## FAQ

- **Why on-chain?** The investor is a different party from the manager. HCS and the vault give them proof without trusting the manager. For a single user this adds nothing.
- **Why testnet?** Herdr currently runs on Hedera testnet. Mainnet support is on the [roadmap](roadmap.md).
- **Why synthetic h-tokens?** Real tokenized stocks exist only on mainnet. The h-token venue gives the same trade surface with real Hyperliquid prices ([contracts](../contracts/overview.md), [pricing](../mechanics/pricing-and-nav.md)).
