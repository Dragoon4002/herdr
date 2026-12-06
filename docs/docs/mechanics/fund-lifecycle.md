---
sidebar_position: 2
title: Fund Lifecycle
---

# Fund Lifecycle


## Investor states

```mermaid
stateDiagram-v2
  [*] --> Funded: Faucet.drip (10,000 hUSDC / 24h)
  Funded --> PendingDeposit: approve + requestDeposit
  PendingDeposit --> Funded: cancelDeposit
  PendingDeposit --> Holder: settle (shares minted at NAV)
  Holder --> PendingRedeem: requestRedeem (shares escrowed)
  PendingRedeem --> Funded: settle (hUSDC at NAV)
  Holder --> Exited: emergencyExit (in-kind, any time)
  Exited --> [*]
```

## Deposit and redeem

```mermaid
sequenceDiagram
  participant I as Investor (MetaMask)
  participant V as FundVault
  participant S as Anyone (desk or investor)
  participant O as PriceOracle
  I->>V: hUSDC.approve, requestDeposit(amount)
  Note over V: queued, excluded from NAV
  S->>O: prices posted just-in-time
  S->>V: settle()
  V->>V: mint shares at sharePriceUsd
  V-->>I: shares
  I->>V: requestRedeem(shares)
  S->>V: settle()
  V-->>I: hUSDC at NAV (sells pro-rata slice if cash short)
```

- Minimum deposit 1 hUSDC; TVL cap enforced.
- Everyone settled in the same `settle()` gets the same share price.
- If `settle()` is called without fresh prices it reverts until the desk posts them.

## Emergency exit

`emergencyExit(shares)` pays a pro-rata, **in-kind** slice of every holding. It needs no price and works while paused or stale. This is the investor's guarantee against a manager who disappears or a broken oracle.

## Manager controls

| Action | Where |
|---|---|
| Create fund | Dashboard fund screen, `FundFactory.createFund` |
| Settle now | Dashboard fund screen, prices posted first, `POST /fund/settle` |
| Pause | manager calls `setPaused` on the vault (the desk kill switch only stops the risk gate) |
| Change executor / identity | `setExecutor`, `setIdentity` |

The manager cannot withdraw funds ([FundVault](../contracts/fund-vault.md)).
