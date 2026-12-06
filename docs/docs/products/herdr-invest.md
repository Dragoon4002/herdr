---
sidebar_position: 2
title: Herdr Invest
---

# Herdr Invest


The fund's investor portal, hosted by the manager (one portal per fund). **Static, no backend**, separate from the Desk. User guide: [Use Herdr Invest](../guides/use-herdr-invest.md). Reads Hedera (JSON-RPC on chain 296 and the testnet mirror node) and public Hyperliquid prices for the live NAV. Code: `main/invest/` (Next.js static export), dev port 3102.

Routes: `/` (landing and fund list), `/fund`, `/faucet`. Set `NEXT_PUBLIC_MOCKS=1` to develop against mock data.

**Single-fund mode.** A manager who hosts the portal for one fund sets `NEXT_PUBLIC_FUND_ADDRESS` to the vault address. `/` then shows that fund directly, and the fund list and the Funds link are hidden.

## Pages

| Page | Shows |
|---|---|
| Landing + fund list | pitch, funds from `FundFactory.funds()` (hidden in single-fund mode) |
| Fund page | live NAV, share price and its history per settlement, holdings, mandate (allowed assets, TVL cap, max trade %), AI identity (UAID, profile, HashScan) |
| Live NAV and holdings | vault holdings valued at live Hyperliquid prices, updated in the browser. This is an off-chain estimate; the on-chain NAV used by `settle()` comes from the oracle |
| AI decisions feed | this vault's messages from its decisions topic: verdict, confidence, p_up, summary, linked `trade` and `settle` messages, debate hash. Shows the latest 3 with **Show more**; each entry is collapsible and links "HCS message #N" to HashScan |
| Wallet panel | MetaMask connect + add chain 296, shares, position value, pending deposit / redeem |

## Actions (MetaMask)

| Action | Call |
|---|---|
| Faucet | `Faucet.drip()`: 10,000 hUSDC per 24 h. Warns when the wallet has no test HBAR for gas and links the Hedera faucet |
| Deposit | `hUSDC.approve(vault)`, then `vault.requestDeposit(amount)`; `cancelDeposit()`. Allowlisted wallets only |
| Redeem | `vault.requestRedeem(shares)` |
| Settle | `vault.settle()` (anyone; needs fresh prices) |
| Emergency exit | `vault.emergencyExit(shares)`: in-kind tokens, works when paused |

Every tx links to HashScan. If MetaMask reports no receipt, the site checks the result on the mirror node; a `WRONG_NONCE` error comes with steps to reset the wallet's activity data.

## Invite-only funds

Each vault keeps an investor allowlist that the manager controls. A connected wallet that is not on it sees **"This fund is invite-only. Send your wallet address to the manager."** with its address, and cannot deposit. Removing a wallet never traps funds: redeem, cancel deposit and emergency exit stay open to everyone holding shares or a pending deposit.

```mermaid
flowchart LR
  W["MetaMask"] -- "JSON-RPC (chain 296)" --> C["FundVault / Faucet / FundFactory"]
  S["Invest static site"] -- "JSON-RPC reads" --> C
  S -- "mirror node REST" --> H[("HCS decisions")]
  S -- "WebSocket mids" --> HL["Hyperliquid (live NAV)"]
  S --> W
```

## Why separate and static

- The investor must not depend on the manager's server: everything shown is chain or HCS state, plus public Hyperliquid prices for the live NAV estimate.
- Anyone can host it; nothing to secure or keep running.
- Contract addresses come from `contracts/deployments/testnet.json` at build.
