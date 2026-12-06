---
sidebar_position: 3
title: Onboarding
---

# Onboarding


Manager side: one command, then browser setup. Investors need only MetaMask.

```mermaid
flowchart LR
  A["0 Install<br/>install.sh"] --> B["1 Secure<br/>setup code + passphrase"]
  B --> C["2 Connections<br/>RPC, news, Telegram"]
  C --> D["3 AI model<br/>connect, test, map roles"]
  D --> E["4 Forecast + watchlist"]
  E --> F["5 Create fund<br/>identity + vault"]
  F --> G["6 Invite investors<br/>allowlist"]
  G --> H["7 First run<br/>paper mode"]
```

The setup wizard covers: passphrase, AI model, forecasting, wallet, connections, risk limits, watchlist, an optional Fund step and a finish step. A fund can also be created later with **New fund** on the Vault page.

## Step 0: Install

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash   # then open http://localhost:8000
```

The installer clones the repo, writes `.env` (asking for the testnet key), uses the GPU for Kronos when it finds one, starts the stack and prints the setup code. Manual install: `cp .env.example .env && make up`. See [Running locally](../development/running-locally.md).

- Infra passwords and the master key (`herdr-keys` volume) are generated on first boot.
- Testnet operator key goes in `.env` as `HEDERA_TESTNET_OPERATOR_KEY` (never shown in UI, DB or logs).
- Optional profiles: `ollama` (local LLM), `gpu` (Kronos on CUDA).

## Step 1: Secure the instance

- The Orchestrator logs a one-time **setup code** at boot.
- Enter setup code + **passphrase** (8 chars or more): argon2id hash stored, you are logged in.
- Later: login with passphrase; sessions are HttpOnly cookies; rate-limited.

## Step 2: Connections

- Hedera RPC URL and other keys are entered in the UI and stored encrypted (secrets vault). The DB value wins over `.env`.
- Optional: news keys, Telegram bot.

## Step 3: AI model

Add a connection (OpenAI-compatible, Anthropic, or Ollama), discover models, test (tool call + JSON), map roles (deep / quick / chat / compiler). See [LLM connections](../ai/llm-connections.md). First boot with `GROQ_API_KEY` seeds a Groq connection automatically.

## Step 4: Forecast + watchlist

Kronos backend (built-in CPU / GPU / native / remote / off), preset, watchlist of h-token assets.

## Step 5: Create the fund

In the setup wizard's Fund step or with **New fund** on the Vault page:

1. Name, symbol, allowed assets, TVL cap, max trade % (default 20%).
2. The desk creates the agent identity: HCS-14 UAID, decisions topic, HCS-11 profile topic, account memo ([agent identity](../hedera/agent-identity.md)).
3. `FundFactory.createFund(...)` with the operator as executor, giving the vault address.
4. UAID, topics, vault and HashScan links are shown. The fund appears on [Herdr Invest](herdr-invest.md). The manager's own wallet is on the investor allowlist from the start.

## Step 6: Invite investors

Deposits are invite-only. Investors send their wallet address; add it in the **Investors** panel on the Vault page. Remove it the same way; a removed investor can still redeem or exit.

## Step 7: First run

- Starts in **paper**; testnet-live is a separate typed confirmation.
- Risk limits come from a preset, editable on the Limits page.
- Suggested: "Run committee now" on an asset.

## Principles

- Nothing spends HBAR without a click (fund creation, investor changes, live mode). The price bot is the exception: it posts oracle prices every few minutes while the operator key is set.
- Paper first; live is deliberate.
- Every choice is editable later in Settings.
