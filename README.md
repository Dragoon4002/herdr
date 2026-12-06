# Herdr

Self-hosted AI fund on Hedera. A committee of LLM agents debates every trade; a deterministic executor (the only key holder) enforces your risk limits. Paper trading by default, live means Hedera mainnet.

## Run

One command (clones, writes `.env`, uses the GPU when present, starts the stack, prints the setup code):

```bash
curl -fsSL https://raw.githubusercontent.com/snehendu098/herdr/main/install.sh | bash
```

Or by hand:

```bash
cp .env.example .env   # optional keys
make up                # http://localhost:8000
```

Requires Docker. Optional profiles: `ollama` (local LLM), `gpu` (forecasting on CUDA).

## Deploy a bench

1. Create an ECDSA account on [portal.hedera.com](https://portal.hedera.com) (testnet) and copy its hex private key. It becomes the bench's executor: it signs fund creation, vault trades and HCS logs, and pays testnet gas.
2. `cp .env.example .env`, set `HEDERA_TESTNET_OPERATOR_KEY`.
3. `make up`, then grab the setup code: `docker compose -f deploy/docker-compose.yml logs orchestrator | grep "setup code"`.
4. Open http://localhost:8000/setup (`HERDR_GATEWAY_PORT` changes the port) and walk the wizard: passphrase → AI model → wallet → risk → watchlist → **Fund**.
5. The Fund step registers the AI identity (HCS-14 UAID, decisions topic, HCS-11 profile topic, account memo) and deploys the vault through `FundFactory` with the executor key as manager and executor. The fund then shows up on Herdr Invest. More funds: Vault page → New fund.

Contracts are already on testnet (`contracts/deployments/testnet.json`). A vault change ships as a new factory over the same tokens/oracle/venue: `forge script contracts/script/DeployFactory.s.sol` (updates `factory` in the JSON; copy it to `invest/src/config/deployments.json`). `Deploy.s.sol` redeploys everything.

## Develop

```bash
make check             # gofmt, go vet, wallet import check, tests (needs Docker for Postgres/Redis)
make test-short        # unit tests only
```

## Deploy

Herdr Invest (`invest/`) is a static Next.js export with no backend; it reads Hedera and writes through MetaMask.

```bash
cd invest && bun install && bun run build   # static site in invest/out
```

On Vercel: import the repo, set Root Directory to `invest`, framework Next.js, then deploy. Contract addresses come from `invest/src/config/deployments.json`.

### Investor portal

Each fund owner self-hosts their own portal. Set `NEXT_PUBLIC_FUND_ADDRESS` (see `invest/.env.example`) to your vault and `/` opens that fund directly; the fund list and other funds are hidden. Vaults are invite-only: only allowlisted wallets can deposit, while redeem and emergency exit stay open to every holder. Manage the allowlist on the bench Vault page → Investors (each add/remove is a manager-signed vault tx with a HashScan link). Everyone else sees "This fund is invite-only".
