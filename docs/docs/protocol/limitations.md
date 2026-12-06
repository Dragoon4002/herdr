---
sidebar_position: 4
title: Limitations and Trust Assumptions
---

# Limitations and Trust Assumptions

Herdr reduces what an investor must trust. It does not remove it. This page lists what the design still relies on. Contract statements below are checked against `contracts/src`. Statements about off-chain services describe their intended behaviour.

:::caution
Testnet only. h-tokens are synthetic and have no redeemable backing. Do not treat NAV as money.
:::

## Price oracle

- One poster address posts every price (`setPrices`). The deployer owns the oracle and can replace the poster with `setPoster`.
- The jump guard (10%) and staleness limit (30 minutes) bound ordinary mistakes. The owner's `forcePrices` skips the jump guard.
- `settle()` mints and redeems shares at the NAV computed from these prices. A wrong or malicious price right before `settle()` mis-prices deposits and redemptions and dilutes other holders.
- Every post is also logged to HCS with the oracle tx hash, which makes manipulation detectable after the fact. It does not prevent it.

## Token ownership

h-tokens have no fixed supply on testnet (see [h-tokens](../contracts/overview.md#h-tokens-htoken-plain-erc-20)).

The deployer owns every `HToken` and can call `setMinter` to authorise any address. A minter can mint h-tokens straight into a vault, which raises NAV without a matching deposit. The `Faucet` mints 10,000 hUSDC per address per day with no sybil protection. h-tokens are synthetic by design and carry no redeemable value.

## Key concentration

`Deploy.s.sol` makes the deployer the oracle owner, the oracle poster and the token owner. The desk then uses the operator key as executor, price poster and fund creator (and therefore manager). Compromise of that key lets an attacker act as executor, price poster and manager at once.

## Executor loss

`FundVault` has no function that sends assets to the manager or executor. The executor can still lose money: each trade may move up to `maxTradeBps` of NAV (default 20%) between any two allowlisted tokens, `minOut` is chosen by the caller, and the contract has no cumulative or per-day cap. Daily caps, drawdown limits and approvals are enforced off-chain by the risk gate, and the manager can skip the risk gate for a single order (**Execute without risk checks**). The on-chain `maxTradeBps` cap still applies.

## Kill switch

The desk kill switch sets `exec.mode.paused` in Postgres, which makes the risk gate reject every proposal. It does not call `FundVault.setPaused`. The manager can pause the vault on-chain separately. A compromised or bypassed executor service is therefore not stopped by the kill switch alone.

## Manager powers

The manager can pause, replace the executor with `setExecutor` (any address, effective immediately, no delay), update the identity strings and add or remove investors with `setInvestor`. Removing an investor blocks only new deposits; it cannot lock anyone in, because redeem, cancel and emergency exit do not check the allowlist. A replacement executor is bound by the same `trade()` rules: allowlisted tokens only (fixed at deployment), at most `maxTradeBps` of NAV per trade, the fixed venue, output to the vault. It cannot add assets, change the venue or move funds out. It can still churn the portfolio into any allowlisted token, subject to oracle prices.

## Live NAV is an estimate

Herdr Invest shows a live NAV from Hyperliquid prices in the browser. It is not the on-chain NAV: deposits and redemptions settle at the oracle prices posted before `settle()`, so the two can differ between posts.

## The venue is not a market

`HerdrVenue` burns the input token and mints the output token at the oracle price minus 10 bps. Fills are unconditional: there is no liquidity, depth, slippage, latency or MEV. Reported performance therefore follows oracle prices, not achievable execution. On mainnet, trades go through real liquidity, so fill quality, slippage and settlement time become real risks and the venue and vault must be redesigned for them.

## Ownership

| Item | Owner or minter (specified) |
|---|---|
| h-tokens | owner = deployer; minters = `HerdrVenue` (all) and `Faucet` (hUSDC); owner can add minters |
| `PriceOracle` | owner = deployer; poster = deployer at deployment, changeable by the owner |
| `FundVault` | manager = caller of `createFund`; executor = address passed to `createFund`, replaceable by the manager; investor allowlist = manager-controlled, starts with the manager |

## AI

The model only proposes. A prompt-injected or hallucinating model can still propose a bad trade that passes the risk gate. Limits, approvals and the kill switch bound the damage; they do not make decisions correct.

## Hardening under consideration

Not commitments:

- separate keys for oracle poster, executor and manager;
- multiple price posters with a median, or a deviation check between posts;
- a delay or multisig on `forcePrices` and `setExecutor`;
- an on-chain cumulative loss cap or per-day trade cap.
