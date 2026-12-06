---
title: Run the desk
slug: /run-the-desk
---

# Run the desk

The desk is where you, the fund manager, run your fund: create the vault, invite investors, and trade with an AI committee behind you. It runs on your own computer or server. Nobody else hosts it, and your keys never leave it.

## What you need

- A computer or server with [Docker](https://docs.docker.com/get-docker/) installed.
- A Hedera testnet account from [portal.hedera.com](https://portal.hedera.com) (free). Copy its **ECDSA private key**; the desk uses it to create your fund and place trades. Use the portal faucet to give it some test HBAR for fees.
- An AI model: an API key from OpenAI, Anthropic or Groq, or a local model with Ollama.
- Optional: an NVIDIA GPU makes price forecasts faster. The installer finds it automatically.

## 1. Install

Run one command:

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
```

It downloads Herdr, asks for your Hedera key (hidden while you type), starts everything and prints two things:

- the address of your desk, **http://localhost:8000/setup**
- a one-time **setup code**

The first start takes a few minutes.

## 2. Set up your desk

Open the address and enter the setup code. The wizard walks you through:

1. **Passphrase.** You sign in with it, and it protects your keys. Keep it safe; it can't be recovered.
2. **AI model.** Paste an API key or point it at Ollama.
3. **Wallet and connections.** Your Hedera key is already set by the installer.
4. **Risk limits.** Per-trade cap, daily cap, maximum drawdown, and the trade size above which you must approve. Only you can loosen these later.
5. **Watchlist.** The assets the desk follows.
6. **Fund.** Name and symbol. Herdr creates your fund's vault on Hedera, gives your AI agent an on-chain identity, and opens a public decision log. This takes about 15 seconds.

The desk starts in **paper** mode (simulated trades). Switch to **live** when you're ready; you'll be asked to type `GO LIVE`.

## 3. Invite your investors

Your fund is **invite-only**. Only wallets you approve can deposit.

1. Open **Vault → Investors**.
2. Paste an investor's wallet address and click **Add**. Each change is a transaction on Hedera with a HashScan link.
3. Send your investors the link to your investor portal (see [Use Herdr Invest](./use-herdr-invest.md)).

Removing an investor stops new deposits only. They can still redeem or exit at any time.

## 4. Trade with the AI

**Ask the desk.** In **Chat**, ask about any asset in plain English:
- "hBTC Kronos forecast for 24h": a price forecast with the chance of going up and the expected range.
- "What is the bear case on hNVDA?"
- "How did hETH trade this week?"

**Convene the committee.** In **Committee**, pick an asset and click **Convene**. Analysts report (charts, news, on-chain, derivatives), a bull and a bear debate, a risk team sizes the trade, and a portfolio manager gives a verdict. You watch it live and click **Execute** if you agree.

**Place your own orders.** Type "Buy $200 of hNVDA" in chat. The desk skips the committee (it's your call) and shows an order card:
- **Execute** runs the order through your risk limits.
- **Execute without risk checks** sends it straight to the vault. The vault's own limit still applies: one trade can't exceed 20% of the fund.

**Automate with strategies.** In **Strategies → New strategy**, describe a rule in plain English, for example:

> Buy hNVDA on daily candles when RSI(14) is below 35 and close is under the lower Bollinger band (20, 2). Take profit at 8%, stop at 4%, fixed size $100.

Click **Turn into rules**, then **Run backtest** to see how it would have done, then **Save**. The desk watches the market and proposes the trade when the rule fires.

Every trade the AI proposes goes through your risk limits, and nothing moves without a human click.

## 5. Stay in control

- **Limits:** change caps and thresholds any time. Tightening is instant; loosening needs your confirmation.
- **Approvals:** trades above your threshold wait here for you.
- **Pause all:** one switch stops all trading.
- **Orders** and **Decisions:** every trade and every AI decision, with links to Hedera.

## Stop or update

From the folder the installer created:

```bash
docker compose -f deploy/docker-compose.yml down   # stop
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash   # update and restart
```

## Common problems

| Problem | Fix |
|---|---|
| Lost the setup code | `docker compose -f deploy/docker-compose.yml logs orchestrator \| grep "setup code"` |
| Chat says no AI model | add a model in **Settings** |
| An order is denied | the card shows which limit stopped it; raise the limit in **Limits**, or use **Execute without risk checks** |
| Fund creation fails | the Hedera account needs test HBAR for fees |
