---
title: Use Herdr Invest
slug: /herdr-invest
---

# Use Herdr Invest

Herdr Invest is your fund's investor portal. Each fund manager hosts their own, so you get the link from your manager. Through it you put money into the fund, watch what the AI does, and take your money out whenever you want.

You never have to trust the manager's word. The money sits in a vault on Hedera that the AI can trade but can't withdraw from, and every decision the AI makes is published on Hedera.

## What you need

- [MetaMask](https://metamask.io) in your browser.
- A few test HBAR for transaction fees. Get them free at [portal.hedera.com/faucet](https://portal.hedera.com/faucet) by pasting your MetaMask address.
- Your manager's approval. Funds are **invite-only**: send your wallet address to the manager, and they add you on their desk.

## 1. Connect

Open the portal link from your manager and click **Connect**. If MetaMask asks to add or switch to **Hedera testnet**, accept.

If you see "This fund is invite-only", your wallet isn't approved yet. Send the address shown to your manager.

## 2. Get test dollars

The fund runs on Hedera testnet with test dollars called **hUSDC**.

1. Open **Faucet** and click **Claim 10,000 hUSDC** (once every 24 hours).
2. Optional: click **Add hUSDC to MetaMask** to see it in your wallet.

If the button is disabled with "This wallet has no test HBAR for gas", get HBAR from the Hedera faucet first.

## 3. Deposit

1. On the fund page, open **Deposit** and enter an amount.
2. Confirm two transactions in MetaMask: **approve** hUSDC, then **deposit**.
3. Your deposit waits until the fund **settles**. Anyone can trigger it with **Settle now**. Settling turns your deposit into fund shares at the current share price.

## 4. Watch your fund

- **Net asset value** and **Holdings** update live with market prices.
- **AI decisions** lists every call the AI made: the asset, the verdict, its confidence, and a short summary written for investors. Expand an entry for details. Click **HCS message #N** to see the original record on HashScan. The manager can't edit or delete it.

## 5. Take your money out

- **Redeem:** request to sell your shares. At the next settlement you get hUSDC at the current share price.
- **Emergency exit:** leave right away and receive your share of every token the fund holds. It works even if the fund is paused or prices are unavailable, and nobody can block it.

Both stay open to you even if the manager later removes your wallet from the invite list.

## Common problems

| Problem | Fix |
|---|---|
| "This fund is invite-only" | send your wallet address to the manager |
| "Missing or invalid parameters" in MetaMask | the wallet has no HBAR yet; use the Hedera faucet |
| Transaction failed with `WRONG_NONCE` | MetaMask's transaction count is out of sync. In MetaMask: Settings → Advanced → **Clear activity tab data**, then try again. If it still fails, turn on **Customize transaction nonce** and use your account's transaction count from HashScan |
| Deposit shows as pending | it becomes shares at the next settlement; click **Settle now** |

## For managers: host your portal

The portal is a static website that reads only from Hedera; it needs no server of its own. Build it with your fund's vault address:

```bash
cd invest
echo "NEXT_PUBLIC_FUND_ADDRESS=0xYourVault" > .env.local
bun install && bun run build   # website in invest/out
```

Upload `invest/out` to any static host, such as Vercel, Netlify or your own server, and share the link with your investors. Only your fund appears on it.
