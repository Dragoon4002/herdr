---
sidebar_position: 2
title: Fund Lifecycle
---

# Fund Lifecycle


## Investor states

```mermaid
stateDiagram-v2
  [*] --> Funded: Faucet.drip (10,000 hUSDC / 24h)
  Funded --> Invited: manager adds wallet (setInvestor)
  Invited --> PendingDeposit: approve + requestDeposit
  PendingDeposit --> Invited: cancelDeposit
  PendingDeposit --> Holder: settle (shares minted at NAV)
  Holder --> PendingRedeem: requestRedeem (shares escrowed)
  PendingRedeem --> Invited: settle (hUSDC at NAV)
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

- Deposits are invite-only: the wallet must be on the vault's investor allowlist. Otherwise `requestDeposit` reverts `NotInvestor` and Herdr Invest shows "This fund is invite-only".
- Minimum deposit 1 hUSDC; TVL cap enforced.
- Everyone settled in the same `settle()` gets the same share price.
- If `settle()` is called without fresh prices it reverts until the desk posts them.

## Emergency exit

`emergencyExit(shares)` pays a pro-rata, **in-kind** slice of every holding. It needs no price, works while paused or stale, and works for a wallet the manager has removed from the allowlist. This is the investor's guarantee against a manager who disappears or a broken oracle.

## Manager controls

| Action | Where |
|---|---|
| Create fund | **New fund** on the Vault page or the setup wizard's Fund step, `FundFactory.createFund` |
| Invite / remove investors | **Investors** panel on the Vault page, `setInvestor` |
| Settle now | Vault page, prices posted first |
| Pause | manager calls `setPaused` on the vault (the desk kill switch only stops the risk gate) |
| Change executor / identity | `setExecutor`, `setIdentity` |

The manager cannot withdraw funds ([FundVault](../contracts/fund-vault.md)).
