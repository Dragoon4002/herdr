import threading
import time
from datetime import UTC, datetime

import numpy as np
import pandas as pd
import pytest

from app.models import ForecastConfig, ForecastRequest, apply_defaults
from app.predictor import ForecastService, candles_to_frame, future_timestamps, resolve_device
from tests.test_api import make_body, make_candles


class FakeSampler:
    device = "cuda"

    def __init__(self, delay=0.0):
        self.calls = []
        self.delay = delay
        self.active = 0
        self.max_active = 0
        self._guard = threading.Lock()

    def sample(self, candles, horizon, paths, temperature, top_p):
        with self._guard:
            self.active += 1
            self.max_active = max(self.max_active, self.active)
        time.sleep(self.delay)
        self.calls.append((candles, horizon, paths, temperature, top_p))
        ends = np.linspace(0.5, 2.0, paths)
        closes = np.tile(ends[:, None], (1, horizon))
        with self._guard:
            self.active -= 1
        return closes, closes - 0.1


CONFIG = ForecastConfig(paths=30, max_context=256, watchlist=(), tf="1h")


def make_request(**overrides):
    return apply_defaults(ForecastRequest.model_validate(make_body(**overrides)), CONFIG)


def make_service(sampler=None, cache_size=8):
    return ForecastService(
        sampler or FakeSampler(), model_name="Kronos-small", cache_size=cache_size
    )


def test_forecast_returns_contract_fields():
    candles = make_candles(64)
    candles[-1]["c"] = "1.0"
    result = make_service().forecast(make_request(paths=4, candles=candles))
    assert set(result) == {
        "p_up",
        "last",
        "end_p5",
        "end_p50",
        "end_p95",
        "low_p10",
        "regime",
        "model",
        "latency_ms",
    }
    assert result["last"] == "1.0"
    assert result["p_up"] == 0.5
    assert result["regime"] == "choppy"
    assert result["model"] == "Kronos-small"
    assert isinstance(result["latency_ms"], int)
    assert result["end_p50"] == "1.25"
    assert result["low_p10"] == "0.55"


def test_forecast_passes_sampling_params():
    sampler = FakeSampler()
    req = make_request(paths=7, horizon=12, temperature=0.8, top_p=0.5)
    make_service(sampler).forecast(req)
    candles, horizon, paths, temperature, top_p = sampler.calls[0]
    assert (horizon, paths, temperature, top_p) == (12, 7, 0.8, 0.5)
    assert len(candles) == 64


def test_cache_hit_skips_sampler():
    sampler = FakeSampler()
    service = make_service(sampler)
    first = service.forecast(make_request())
    second = service.forecast(make_request())
    assert first == second
    assert len(sampler.calls) == 1


@pytest.mark.parametrize(
    "overrides",
    [
        {"asset": "BTC"},
        {"tf": "4h"},
        {"horizon": 12},
        {"paths": 50},
        {"candles": make_candles(65)},
    ],
)
def test_cache_miss_when_key_changes(overrides):
    sampler = FakeSampler()
    service = make_service(sampler)
    service.forecast(make_request())
    service.forecast(make_request(**overrides))
    assert len(sampler.calls) == 2


def test_cache_evicts_least_recently_used():
    sampler = FakeSampler()
    service = make_service(sampler, cache_size=1)
    service.forecast(make_request(asset="A"))
    service.forecast(make_request(asset="B"))
    service.forecast(make_request(asset="A"))
    assert len(sampler.calls) == 3


def test_runs_one_forecast_at_a_time():
    sampler = FakeSampler(delay=0.05)
    service = make_service(sampler)
    threads = [
        threading.Thread(target=service.forecast, args=(make_request(asset=f"A{i}"),))
        for i in range(4)
    ]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    assert sampler.max_active == 1
    assert len(sampler.calls) == 4


def test_candles_to_frame_uses_kronos_columns():
    req = make_request()
    frame = candles_to_frame(req.candles)
    assert list(frame.columns) == ["open", "high", "low", "close", "volume"]
    assert frame["close"].iloc[-1] == pytest.approx(float(req.candles[-1].c))
    assert frame.dtypes.unique().tolist() == [np.dtype("float64")]


def test_future_timestamps_continue_at_candle_spacing():
    past = pd.Series(pd.date_range(datetime(2026, 1, 1, tzinfo=UTC), periods=10, freq="4h"))
    future = future_timestamps(past, horizon=3)
    assert len(future) == 3
    assert future.iloc[0] == past.iloc[-1] + pd.Timedelta(hours=4)
    assert future.iloc[-1] == past.iloc[-1] + pd.Timedelta(hours=12)


def test_service_reports_sampler_device():
    assert make_service().device == "cuda"


def test_resolve_device_keeps_explicit_choice():
    assert resolve_device("cpu") == "cpu"
    assert resolve_device("cuda") == "cuda"


@pytest.mark.parametrize(
    "cuda,mps,expected", [(True, True, "cuda"), (False, True, "mps"), (False, False, "cpu")]
)
def test_resolve_device_auto_prefers_cuda_then_mps(monkeypatch, cuda, mps, expected):
    import torch

    monkeypatch.setattr(torch.cuda, "is_available", lambda: cuda)
    monkeypatch.setattr(torch.backends.mps, "is_available", lambda: mps)
    assert resolve_device("auto") == expected
