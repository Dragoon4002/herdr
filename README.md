# Herdr

Self-hosted AI fund on Hedera. A committee of LLM agents debates every trade; a deterministic executor (the only key holder) enforces your risk limits. Paper trading by default, live means Hedera mainnet.

## Run

```bash
cp .env.example .env   # optional keys
make up                # http://localhost:3000
```

Requires Docker. Optional profiles: `ollama` (local LLM), `gpu` (forecasting on CUDA).

## Develop

```bash
make check             # gofmt, go vet, wallet import check, tests (needs Docker for Postgres/Redis)
make test-short        # unit tests only
```

## Docs

Documentation lives in `docs/` (Docusaurus).

```bash
cd docs && bun install && bun run start   # http://localhost:3109
bun run build                             # static site in docs/build
```

The landing site links to it through `NEXT_PUBLIC_DOCS_URL`.

## Deploy

Herdr Invest (`invest/`) is a static Next.js export with no backend; it reads Hedera and writes through MetaMask.

```bash
cd invest && bun install && bun run build   # static site in invest/out
```

On Vercel: import the repo, set Root Directory to `invest`, framework Next.js, then deploy. Contract addresses come from `invest/src/config/deployments.json`.
