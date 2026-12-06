---
sidebar_position: 3
title: FundFactory and Faucet
---

# FundFactory and Faucet

:::note[Verified against source]
Checked against `contracts/src` (Solidity 0.8.24). Where this page states a rule, it is enforced by the contract code cited.
:::

## FundFactory

- `createFund(name, symbol, executor, allowedAssets, tvlCap, maxTradeBps, uaid, decisionsTopic)` deploys a new vault with `manager = msg.sender`. Plain `new`, no clones.
- Registry: `funds()` plus event `FundCreated(vault, manager, name, symbol)`. [Herdr Invest](../products/herdr-invest.md) lists funds from it.

```mermaid
sequenceDiagram
  participant M as Manager (Dashboard)
  participant X as Executor
  participant ID as identity.Ensure
  participant F as FundFactory
  participant I as Invest site
  M->>X: create fund (name, symbol, allowlist, caps)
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
