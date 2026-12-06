---
sidebar_position: 2
title: FundVault
---

# FundVault

:::note[Verified against source]
Checked against `contracts/src` (Solidity 0.8.24). Where this page states a rule, it is enforced by the contract code cited.
:::

One per fund. ERC-20 shares (18 dp), asset = hUSDC.

## Permissions

| Who | Can |
|---|---|
| Investor | `requestDeposit(usdc)` (approve first, at least 1 hUSDC, respects TVL cap) · `cancelDeposit()` · `requestRedeem(shares)` (shares escrowed) · `emergencyExit(shares)` |
| Anyone | `settle()`: needs fresh prices; mints pending deposits at NAV, pays redemptions in hUSDC, sells a pro-rata slice of other holdings via the venue if cash is short |
| Executor | `trade(in, out, amountIn, minOut, decisionId)` only |
| Manager | `setPaused`, `setExecutor`, `setIdentity(uaid, decisionsTopic)` |

## Trade rules

Executor only · not paused · both tokens allowlisted · `amountIn` within the free balance · value of `tokenIn` at most `maxTradeBps` of fresh NAV (default 2000 = **20%**) · only through the venue fixed at deployment (`immutable`) · output minted to the vault (the caller of `venue.swap`).

## Immutable parameters

`asset`, `manager`, `venue`, `oracle`, `tvlCap` and `maxTradeBps` are `immutable`. The allowlist is built in the constructor and can never be extended. The manager cannot loosen caps, add assets or change the venue; only `executor`, `paused` and the identity strings are mutable.

## Safety

There is **no function that lets the manager or executor move assets out**. `emergencyExit` returns a pro-rata, in-kind slice of every holding, needs no price, and works while paused. The TVL cap limits exposure.

```mermaid
flowchart TB
  subgraph allowed["Allowed paths"]
    E["Executor"] -- "trade(...)" --> V["FundVault"]
    V -- "swap, output to vault" --> VE["HerdrVenue"]
    I["Investor"] -- "emergencyExit" --> V
    V -- "pro-rata in-kind" --> I
  end
  M["Manager / Executor"] -. "withdraw: no such function" .-x V
```

## Views

`navUsd()` (8 dp, held assets at oracle, excludes pending deposits) · `sharePriceUsd()` (1.00 at zero supply) · `holdings()` · `pendingOf(investor)` · `pendingTotals()` · `allowedAssets()` · `manager()` `executor()` `uaid()` `decisionsTopic()` `tvlCap()` `maxTradeBps()` `paused()`.

## Events

`DepositRequested`, `RedeemRequested`, `Settled(nav, sharePrice, deposits, redemptions, ts)`, `Traded(decisionId, in, out, amountIn, amountOut)`, `EmergencyExit`.

Share accounting uses a virtual offset (`VIRTUAL_SHARES = 1e10`, `VIRTUAL_USD = 1`) to blunt first-deposit inflation. If cash is still short after selling holdings during `settle()`, redemptions are paid pro-rata to the cash raised.

The `decisionId` in `Traded` is a `bytes32` and links the on-chain trade to the HCS `decision` message ([HCS topics](../hedera/hcs-topics.md)).
