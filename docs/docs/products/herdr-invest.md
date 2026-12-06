---
sidebar_position: 2
title: Herdr Invest
---

# Herdr Invest


The public investor site. **Static, no backend**, separate from the Desk. Reads only Hedera: JSON-RPC (chain 296) and the testnet mirror node. Code: `main/invest/` (Next.js static export), dev port 3102.

Routes: `/` (landing and fund list), `/fund`, `/faucet`. Set `NEXT_PUBLIC_MOCKS=1` to develop against mock data.

## Pages

| Page | Shows |
|---|---|
| Landing + fund list | pitch, funds from `FundFactory.funds()` / `FundCreated`, NAV and share price per fund |
| Fund page | NAV, share price, holdings (`holdings()`), performance from `Settled` events, mandate (allowed assets, TVL cap, max trade %), AI identity (UAID, profile, HashScan) |
| Live AI feed | decisions topic from the mirror node: verdict, confidence, p_up, summary, linked `trade` and `settle` messages, debate hash |
| Price log | global prices topic (`px` messages + oracle tx links) |
| Wallet panel | MetaMask connect + add chain 296, hUSDC balance, shares, pending deposit / redeem |

## Actions (MetaMask)

| Action | Call |
|---|---|
| Faucet | `Faucet.drip()`: 10,000 hUSDC per 24 h |
| Deposit | `hUSDC.approve(vault)`, then `vault.requestDeposit(amount)`; `cancelDeposit()` |
| Redeem | `vault.requestRedeem(shares)` |
| Settle | `vault.settle()` (anyone; needs fresh prices) |
| Emergency exit | `vault.emergencyExit(shares)`: in-kind tokens, works when paused |

Every tx links to HashScan.

```mermaid
flowchart LR
  W["MetaMask"] -- "JSON-RPC (chain 296)" --> C["FundVault / Faucet / FundFactory"]
  S["Invest static site"] -- "JSON-RPC reads" --> C
  S -- "mirror node REST" --> H[("HCS decisions + prices")]
  S --> W
```

## Why separate and static

- The investor must not depend on the manager's server: everything shown is chain or HCS state.
- Anyone can host it; nothing to secure or keep running.
- Contract addresses come from `contracts/deployments/testnet.json` at build.
