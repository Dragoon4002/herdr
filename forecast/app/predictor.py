import threading
import time
from collections import OrderedDict
from typing import Any, Protocol

import numpy as np
import pandas as pd

from app.config import Settings
from app.models import KRONOS_MAX_CONTEXT, Candle, ForecastRequest
from app.summary import summarize_paths

SIGNIFICANT_DIGITS = 8


class PathSampler(Protocol):
    device: str

    def sample(
        self, candles: list[Candle], horizon: int, paths: int, temperature: float, top_p: float
    ) -> tuple[np.ndarray, np.ndarray]: ...


def candles_to_frame(candles: list[Candle]) -> pd.DataFrame:
    rows = [(c.o, c.h, c.l, c.c, c.v) for c in candles]
    return pd.DataFrame(rows, columns=["open", "high", "low", "close", "volume"]).astype(float)


def future_timestamps(past: pd.Series, horizon: int) -> pd.Series:
    step = past.diff().median()
    return pd.Series([past.iloc[-1] + step * (i + 1) for i in range(horizon)])


def format_price(value: float) -> str:
    return np.format_float_positional(
        value, precision=SIGNIFICANT_DIGITS, unique=True, fractional=False, trim="-"
    )


def resolve_device(requested: str) -> str:
    if requested != "auto":
        return requested
    import torch

    if torch.cuda.is_available():
        return "cuda"
    if torch.backends.mps.is_available():
        return "mps"
    return "cpu"


class KronosSampler:
    def __init__(self, settings: Settings):
        import torch

        from kronos import Kronos, KronosPredictor, KronosTokenizer

        self._torch = torch
        self._seed = settings.seed
        self.device = resolve_device(settings.device)
        tokenizer = KronosTokenizer.from_pretrained(settings.tokenizer_id).eval()
        model = Kronos.from_pretrained(settings.model_id).eval()
        # Callers trim context per request; the predictor only needs the model's hard limit.
        self._predictor = KronosPredictor(
            model, tokenizer, device=self.device, max_context=KRONOS_MAX_CONTEXT
        )

    def sample(
        self, candles: list[Candle], horizon: int, paths: int, temperature: float, top_p: float
    ) -> tuple[np.ndarray, np.ndarray]:
        if self._seed is not None:
            self._torch.manual_seed(self._seed)
        frame = candles_to_frame(candles)
        past = pd.Series([c.ts for c in candles])
        future = future_timestamps(past, horizon)
        # Repeat the input per path: sample_count>1 would average paths into one mean path.
        predictions = self._predictor.predict_batch(
            [frame] * paths,
            [past] * paths,
            [future] * paths,
            pred_len=horizon,
            T=temperature,
            top_p=top_p,
            sample_count=1,
            verbose=False,
        )
        closes = np.stack([p["close"].to_numpy() for p in predictions])
        lows = np.stack([p["low"].to_numpy() for p in predictions])
        return closes, lows


class ForecastService:
    def __init__(self, sampler: PathSampler, model_name: str, cache_size: int):
        self._sampler = sampler
        self._model_name = model_name
        self._cache_size = cache_size
        self._cache: OrderedDict[tuple, dict[str, Any]] = OrderedDict()
        # One inference at a time keeps CPU/GPU memory bounded; cache hits queue behind it.
        self._lock = threading.Lock()

    @property
    def device(self) -> str:
        return self._sampler.device

    def forecast(self, req: ForecastRequest) -> dict[str, Any]:
        key = (
            req.asset,
            req.tf,
            req.candles[-1].ts,
            len(req.candles),
            req.horizon,
            req.paths,
            req.temperature,
            req.top_p,
        )
        with self._lock:
            if key in self._cache:
                self._cache.move_to_end(key)
                return self._cache[key]
            result = self._run(req)
            self._remember(key, result)
            return result

    def _run(self, req: ForecastRequest) -> dict[str, Any]:
        started = time.perf_counter()
        closes, lows = self._sampler.sample(
            req.candles, req.horizon, req.paths, req.temperature, req.top_p
        )
        last = req.candles[-1].c
        summary = summarize_paths(closes, lows, float(last))
        return {
            "p_up": summary.p_up,
            "last": format(last, "f"),
            "end_p5": format_price(summary.end_p5),
            "end_p50": format_price(summary.end_p50),
            "end_p95": format_price(summary.end_p95),
            "low_p10": format_price(summary.low_p10),
            "regime": summary.regime,
            "model": self._model_name,
            "latency_ms": round((time.perf_counter() - started) * 1000),
        }

    def _remember(self, key: tuple, result: dict[str, Any]) -> None:
        self._cache[key] = result
        if len(self._cache) > self._cache_size:
            self._cache.popitem(last=False)
