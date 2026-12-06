---
sidebar_position: 3
title: Trust Model
---

# Trust Model


```mermaid
flowchart TB
  LLM["LLM / AI committee<br/>proposes only"] --> RG["Risk gate (Executor)<br/>deterministic, no LLM"]
  RG -- "executor key: trade only" --> VAULT["FundVault<br/>allowlist, max trade %, fixed venue"]
  MGR["Manager<br/>approvals, limits, kill switch"] --> RG
  VAULT -. "no withdraw path" .-> X["manager / executor"]
  INV["Investor"] -- "requestRedeem, emergencyExit" --> VAULT
```

## Boundaries

- **Investor and manager: enforced on-chain.** The vault has no withdraw path for manager or executor. Trades go only through the fixed venue, on allowlisted assets, up to `maxTradeBps` of NAV, with output always to the vault.
- **AI and money: the LLM only proposes.** The deterministic [risk gate](../ai/risk-gate.md) decides. The executor key can only call `trade`. Only the human manager can skip the gate, one order at a time (**Execute without risk checks**); AI and agents cannot.
- **Desk and public: no link.** The desk is private (login, encrypted secrets vault). Invest has no backend and never talks to the desk. HCS and chain state are its inputs, plus public Hyperliquid prices for the live NAV estimate.

## Safety layers

1. **LLM only proposes.** No key, no limit writes, no approvals from the model or external agents.
2. **Risk gate** in the Executor: kill switch, mode match, stale price, per-trade cap, daily cap, risk per trade, max position, drawdown kill, slippage, oracle deviation, p_up filter and cooldown (AI proposals only), pair support, balance. Every result logged.
3. **Human approvals** above a size threshold; loosening limits needs confirmation.
4. **Kill switch:** pause all from any screen. This stops the risk gate; the manager pauses the vault on-chain with `setPaused`.
5. **On-chain:** trade-only executor, allowlist, 20% per-trade cap, no withdraw, emergency exit.

## What each key can do

| Key | Holder | Can |
|---|---|---|
| Operator key (testnet) | Executor + price bot, from env `HEDERA_TESTNET_OPERATOR_KEY` | `FundVault.trade`, oracle `setPrices`, HCS submit, `createFund` (which makes it the vault manager, so it also signs `setInvestor`). Never logged or returned by an API |
| Manager | fund creator (`msg.sender` of `createFund`) | `setPaused`, `setExecutor`, `setIdentity`, `setInvestor` (deposit allowlist). Cannot move assets |
| Investor wallet | MetaMask | deposit (if allowlisted), redeem, exit, settle |

## Secrets at rest

AES-256-GCM in Postgres with a master key file (`internal/vault`). Never returned by APIs. Login: argon2id passphrase hash, first-boot setup code, HttpOnly session cookie.
