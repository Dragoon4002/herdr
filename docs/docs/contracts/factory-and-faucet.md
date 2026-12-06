---
sidebar_position: 3
title: FundFactory and Faucet
---

# FundFactory and Faucet

:::note[Verified against source]
Checked against `contracts/src` (Solidity 0.8.24). Where this page states a rule, it is enforced by the contract code cited.
:::

## FundFactory

- `createFund(name, symbol, executor, allowedAssets, tvlCap, maxTradeBps, uaid, decisionsTopic)` deploys a new vault with `manager = msg.sender`, who starts on the vault's investor allowlist. Plain `new`, no clones.
- The vault code lives inside the factory, so a `FundVault` change ships as a new factory over the same tokens, oracle and venue (`script/DeployFactory.s.sol`). Funds created by an earlier factory are not in the new registry.
- Registry: `funds()` plus event `FundCreated(vault, manager, name, symbol)`. [Herdr Invest](../products/herdr-invest.md) lists funds from it.

```mermaid
sequenceDiagram
  participant M as Manager (Dashboard)
  participant X as Executor
  participant ID as identity.Ensure
  participant F as FundFactory
  participant I as Invest site
  M->>X: New fund (name, symbol, allowed assets, caps)
  X->>ID: UAID + decisions topic + profile topic
  ID-->>X: identity
  X->>F: createFund(..., uaid, decisionsTopic)
  F-->>X: vault address, FundCreated
  I->>F: funds() / FundCreated
```

## Faucet

- `drip()` mints 10,000 hUSDC to the caller, once per 24 h.
- `nextDripAt(who)` returns the next allowed time.
- The Faucet is a minter of the h-tokens, so testers can fund themselves.
