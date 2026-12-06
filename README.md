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
