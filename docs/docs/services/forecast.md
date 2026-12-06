---
sidebar_position: 4
title: Forecast (Kronos)
---

# Forecast Service


Python 3.12 (FastAPI + PyTorch + Kronos), port 8090. No database. Optional bearer token `FORECAST_API_TOKEN`.

## Role

- **Directional filter** before the expensive LLM committee: `p_up` below threshold (default 0.70) skips the run.
- Price band for **stops and sizing**.
- Context for the technical analyst; strategy condition `forecast.p_up`.

## Model

- Kronos is a transformer trained on 12B candles from 45 exchanges. Weights: `NeoQuasar/Kronos-small` + `NeoQuasar/Kronos-Tokenizer-base`, baked into the image at build.
- **N separate paths** (default 30, config 5 to 200, request cap 500) via `predict_batch` with the same input repeated (not `sample_count=100`, which averages paths away).
- Context up to 256 candles by default (`MAX_CONTEXT`).

```mermaid
flowchart LR
  C["Candles"] --> K["Kronos N paths"]
  K --> P["p_up = share ending above last close"]
  K --> L["low_p10 = 10th pct of path minimum lows"]
  K --> R["regime: up / down / choppy"]
  P --> F{"p_up >= threshold?"}
  F -- "no" --> S["skip committee"]
  F -- "yes" --> CM["committee"]
  L --> ST["suggested stop + sizing"]
```

## API

`POST /forecast`

```json
{ "asset": "HBAR", "tf": "1h", "candles": [{"ts": 0, "o": 0, "h": 0, "l": 0, "c": 0, "v": 0}],
  "horizon": 24, "paths": 30, "temperature": 1.0, "top_p": 0.9 }
```

```json
{ "p_up": 0.74, "last": 0.081, "end_p5": 0.074, "end_p50": 0.084, "end_p95": 0.092,
  "low_p10": 0.0765, "regime": "up", "model": "kronos-small", "latency_ms": 4100 }
```

`regime` is `up`, `down` or `choppy`: 0.70 or more is up, 0.30 or less is down (fixed thresholds). Limits: 32 to 5000 candles, horizon up to 256.

Extra routes: `GET /forecast/latest` (precomputed by a background loop over `WATCHLIST`, `FORECAST_TF`, `REFRESH_INTERVAL`), `GET/PUT /config`, `GET /health`.

## Use in the pipeline

- Orchestrator step 2: `p_up` below threshold skips the committee and logs "skipped". Chat "ask" and "Run committee now" skip the filter.
- Risk gate sizing: risk = price minus `low_p10`; quantity so stop loss = risk% of equity, capped by max position.
- Backtests with `forecast.*` conditions only use data up to each candle (no look-ahead).

## Fallback (down, too slow, too little history)

Filter off (committee still gated by strategy rules, cooldowns, daily LLM-run cap) · stop from **ATR** (for example 2xATR) · event `forecast.unavailable`.

## Performance

- **Default CPU**: minutes for a full path batch; acceptable since the filter runs only on triggers and results are cached per (asset, tf, last_candle_ts).
- **Optional GPU**: the `gpu` profile starts `forecast-gpu` (`Dockerfile.gpu`, CUDA). `make forecast-native` runs the service on the host, seconds per run, same API.
- One request at a time per worker, queued.

## Caveats

- Raw forecasts are not alpha: market beta, fees and slippage are not removed. Use as a filter on ideas, not a standalone signal.
- Thin Hedera token history is outside the training domain; strongest on HBAR, BTC, ETH, stocks.
- Sampling is random; fix a seed for reproducible backtests.

Config: `MODEL_ID`, `TOKENIZER_ID`, `DEVICE=auto|cpu|cuda`, `DEFAULT_PATHS=30`, `MAX_CONTEXT=256`, `CACHE_SIZE`, `SEED`.
