---
sidebar_position: 1
title: Pricing and NAV
---

# Pricing and NAV


## Source: Hyperliquid only

`POST https://api.hyperliquid.xyz/info`

| Kind | Request | Field |
|---|---|---|
| Crypto (hHBAR hBTC hETH hSOL) | `{"type":"allMids"}` | mid by coin (`HBAR`, `BTC`...) |
| Stocks + indices (hNVDA ... hSP500, hNDX) | `{"type":"metaAndAssetCtxs","dex":"xyz"}` returns `[meta, ctxs]` | zip `meta.universe[i].name` with `ctxs[i].markPx` (`xyz:NVDA`, `xyz:SP500`, `xyz:XYZ100`) |
| hUSDC | n/a | fixed 1.00 |

- Stocks come from trade[XYZ] HIP-3 perps, which trade around the clock, so there is no weekend gap or market-hours gate on testnet.
- One source keeps it simple: the same numbers feed the committee, the oracle and NAV.

## When prices are posted

The price bot (operator key) posts oracle prices:

- on start and then every 5 minutes, for every h-token, so on-chain NAV tracks the market and an investor's `settle()` usually finds fresh prices;
- before `vault.trade`: the non-cash token of the trade (hUSDC is fixed at 1.00);
- before `settle()`: every **allowed** asset, held or not. The vault values all allowed assets with `freshPrice`, so one missing or stale price reverts `settle()` and `trade()`.

The price bot clamps each move to 950 bps, below the oracle's 1000 bps guard, and reports clamped symbols. Each post is a `PriceOracle.setPrices` tx plus an HCS `px` message on the global prices topic carrying the oracle tx hash. `emergencyExit` needs no price.

```mermaid
sequenceDiagram
  participant X as Executor
  participant P as Price bot
  participant HL as Hyperliquid
  participant O as PriceOracle
  participant T as HCS prices topic
  participant V as FundVault
  X->>P: POST /pricebot/sync {symbols}
  P->>HL: allMids / metaAndAssetCtxs
  HL-->>P: prices
  P->>O: setPrices(assets, prices)
  P->>T: px message (with oracle tx)
  X->>V: trade(...) or settle()
  V->>O: freshPrice (reverts if older than 30 min)
```

## Oracle guards

- 8-decimal USD prices.
- `PriceJump`: a move above 10% vs the previous price reverts (owner `forcePrices` for real gaps).
- `StalePrice`: `freshPrice` reverts if the price is zero or older than 30 min. Trades and settles need fresh prices; if the desk is offline for more than 30 min, an investor-triggered `settle()` reverts until prices are posted again.

## Venue pricing

`amountOut = value(amountIn at freshPrice(in)) / freshPrice(out) - 10 bps fee`. Burn in, mint out, no pool, no slippage beyond `minOut`.

## NAV and shares

- `navUsd` = sum of holdings x oracle price (8 dp); pending deposits excluded.
- `sharePriceUsd` = NAV / supply (1.00 when supply is 0).
- Herdr Invest headlines a **live NAV**: the vault's on-chain holdings valued at live Hyperliquid mids in the browser. It moves with the market between oracle posts and is an estimate only; deposits and redemptions settle at the on-chain NAV.

`settle()` (callable by anyone):

1. checks prices are fresh;
2. mints shares for queued deposits at the current share price;
3. pays queued redemptions in hUSDC at the current share price; if cash is short, sells a pro-rata slice of other holdings through the venue;
4. emits `Settled(nav, sharePrice, deposits, redemptions, ts)`; the desk logs a `settle` message on HCS.

The request/settle queue (instead of instant ERC-4626 deposit) means every investor enters and exits at the same audited NAV. See [Fund lifecycle](fund-lifecycle.md).
