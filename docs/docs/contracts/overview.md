---
sidebar_position: 1
title: Contracts Overview
---

# Contracts Overview

:::note[Verified against source]
Checked against `contracts/src` (Solidity 0.8.24). Where this page states a rule, it is enforced by the contract code cited.
:::

Solidity 0.8.24 + OpenZeppelin, Foundry, in `main/contracts/`. Deployed on Hedera testnet.

Deployed addresses are written to `contracts/deployments/testnet.json` by `script/Deploy.s.sol` (`script/DeployFactory.s.sol` redeploys only the factory). ABIs are in `contracts/abi/`.

| Contract | Hedera testnet address |
|---|---|
| oracle | [`0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a`](https://hashscan.io/testnet/contract/0x4DE3c591DC39b9856d78cc02c31fCEdF2c6a6d2a) |
| venue | [`0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e`](https://hashscan.io/testnet/contract/0xbe333D45FA7930cBE985a45b3a0e892A8fF8F66e) |
| factory | [`0xb243221408869b66646bF3d44B6405CC3135a676`](https://hashscan.io/testnet/contract/0xb243221408869b66646bF3d44B6405CC3135a676) |
| faucet | [`0xA0C18967E4c7148e2af16eacD9e374f863036542`](https://hashscan.io/testnet/contract/0xA0C18967E4c7148e2af16eacD9e374f863036542) |

Prices topic: [`0.0.11761578`](https://hashscan.io/testnet/topic/0.0.11761578).

Demo fund "Herdr Alpha": vault [`0x504aBbf15A72dafDc553Ae73FC4edec5B199F3DA`](https://hashscan.io/testnet/contract/0x504aBbf15A72dafDc553Ae73FC4edec5B199F3DA), decisions topic [`0.0.11761599`](https://hashscan.io/testnet/topic/0.0.11761599).

```mermaid
flowchart LR
  FF["FundFactory"] -- "createFund (new)" --> FV["FundVault (one per fund)"]
  FV -- "trade via fixed venue" --> VE["HerdrVenue"]
  VE -- "burnFrom / mint" --> HT["HToken ERC-20s"]
  FA["Faucet"] -- "mint hUSDC" --> HT
  VE -- "freshPrice" --> OR["PriceOracle"]
  FV -- "freshPrice (NAV)" --> OR
  PB["Price bot (operator)"] -- "setPrices" --> OR
```

## h-tokens (`HToken`, plain ERC-20)

| Symbol | Decimals | Kind | Price source (Hyperliquid) |
|---|---|---|---|
| hUSDC | 6 | stable | `fixed 1.00` |
| hHBAR | 18 | crypto | `HBAR` |
| hBTC | 18 | crypto | `BTC` |
| hETH | 18 | crypto | `ETH` |
| hSOL | 18 | crypto | `SOL` |
| hNVDA | 18 | stock | `xyz:NVDA` |
| hAAPL | 18 | stock | `xyz:AAPL` |
| hTSLA | 18 | stock | `xyz:TSLA` |
| hMSFT | 18 | stock | `xyz:MSFT` |
| hGOOGL | 18 | stock | `xyz:GOOGL` |
| hAMZN | 18 | stock | `xyz:AMZN` |
| hSP500 | 18 | index | `xyz:SP500` |
| hNDX | 18 | index | `xyz:XYZ100` |

:::note[No fixed supply on testnet]
h-tokens have no cap and no backing. Supply is created on demand: the `Faucet` mints 10,000 hUSDC per address per day, and `HerdrVenue` mints the output token and burns the input token on every swap. Balances, NAV and share prices on testnet are therefore synthetic and carry no value.
:::

- Owner = deployer. Minters = `HerdrVenue` (every token) and `Faucet` (hUSDC only), set in `Deploy.s.sol`. `mint` and `burnFrom` (no allowance needed) are minter-only; `setMinter` is owner-only, so the owner can add any minter.
- Plain ERC-20, not HTS, so no token association is needed for vaults or MetaMask users.

## PriceOracle

- USD prices, 8 decimals. `setPrices(assets[], prices[])` is callable only by the poster. The owner (deployer) sets the poster with `setPoster`; at deployment the poster is the deployer.
- Guard: `setPrices` reverts `PriceJump` if a price moves more than 10% (`maxJumpBps` 1000) vs the previous one. The owner's `forcePrices` skips this check (zero prices are still rejected).
- `freshPrice(asset)` reverts `StalePrice` if older than 30 min (`maxAge` 1800 s); hUSDC is always 1.00.
- Event `PricesSet`. Posting is just-in-time, see [Pricing and NAV](../mechanics/pricing-and-nav.md).

## HerdrVenue

- Minter of every h-token. **No liquidity needed.**
- `swap(in, out, amountIn, minOut)`: burns `amountIn` from the caller and mints `amountOut` to the caller (value at `freshPrice` minus **10 bps** fee). Reverts `Slippage` below `minOut` and `SameToken` when `in == out`. Anyone can call it, but only for tokens they hold.
- `quote(in, out, amountIn)` view. Event `Swapped`.

## Design note

Real tokenized stocks and DEX liquidity exist only on mainnet. The oracle-priced mint/burn venue gives the AI a realistic trade surface on testnet using real prices. Mainnet venues are on the [roadmap](../protocol/roadmap.md).

## Tests (Foundry)

`test/Primitives.t.sol`, `test/FundVault.t.sol` cover: happy path (faucet, deposit, settle, trade, redeem); executor and manager cannot extract; emergency exit in-kind while paused and stale; stale price blocks trade and settle; per-trade cap; TVL cap; redeem sells pro-rata when cash is short; deposits at NAV after a gain; first-deposit inflation attack fails; oracle jump limit; venue math; faucet cooldown; factory registry; deposits need an invite, only the manager sets investors, a removed investor can still leave.
