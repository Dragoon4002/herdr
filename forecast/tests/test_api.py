from datetime import UTC, datetime, timedelta

import pytest
from fastapi.testclient import TestClient

from app.main import app, get_service


def make_candles(count, start_px=1.0):
    start = datetime(2026, 1, 1, tzinfo=UTC)
    return [
        {
            "ts": (start + timedelta(hours=i)).isoformat(),
            "o": str(start_px + i * 0.01),
            "h": str(start_px + i * 0.01 + 0.005),
            "l": str(start_px + i * 0.01 - 0.005),
            "c": str(start_px + i * 0.01),
            "v": "1000",
        }
        for i in range(count)
    ]


def make_body(**overrides):
    return {"asset": "HBAR", "tf": "1h", "candles": make_candles(64), "horizon": 24} | overrides


class FakeService:
    device = "mps"

    def __init__(self):
        self.requests = []

    def forecast(self, req):
        self.requests.append(req)
        return {"p_up": 0.5, "model": "fake"}


@pytest.fixture
def fake():
    service = FakeService()
    app.dependency_overrides[get_service] = lambda: service
    yield service
    app.dependency_overrides.clear()


@pytest.fixture
def unloaded():
    app.dependency_overrides[get_service] = lambda: None
    yield
    app.dependency_overrides.clear()


client = TestClient(app)


def test_health_ok_when_model_loaded(fake):
    res = client.get("/health")
    assert res.status_code == 200
    body = res.json()
    assert body["status"] == "ok"
    assert body["service"] == "forecast"
    assert body["checks"] == {"model": "loaded"}
    assert body["device"] == "mps"
    assert set(body["config"]) == {"paths", "max_context", "watchlist", "tf"}


def test_health_degraded_when_model_missing(unloaded):
    res = client.get("/health")
    assert res.status_code == 503
    assert res.json()["status"] == "degraded"
    assert res.json()["checks"] == {"model": "not_loaded"}
    assert res.json()["device"] is None


def test_forecast_unavailable_when_model_missing(unloaded):
    res = client.post("/forecast", json=make_body())
    assert res.status_code == 503
    assert res.json()["error"]["code"] == "forecast_unavailable"


def test_forecast_delegates_to_service(fake):
    res = client.post("/forecast", json=make_body())
    assert res.status_code == 200
    assert res.json() == {"p_up": 0.5, "model": "fake"}
    req = fake.requests[0]
    assert req.paths == 30
    assert req.temperature == 1.0
    assert req.top_p == 0.9


def test_forecast_unavailable_when_inference_fails(fake):
    def explode(_):
        raise RuntimeError("cuda oom")

    fake.forecast = explode
    res = client.post("/forecast", json=make_body())
    assert res.status_code == 503
    assert res.json()["error"]["code"] == "forecast_unavailable"


def test_forecast_keeps_most_recent_256_candles_sorted(fake):
    candles = make_candles(600)
    res = client.post("/forecast", json=make_body(candles=list(reversed(candles))))
    assert res.status_code == 200
    used = fake.requests[0].candles
    assert len(used) == 256
    assert used[-1].ts.isoformat() == candles[-1]["ts"]
    assert used[0].ts.isoformat() == candles[344]["ts"]


@pytest.mark.parametrize(
    "overrides",
    [
        {"candles": make_candles(10)},
        {"horizon": 0},
        {"horizon": 10_000},
        {"paths": 0},
        {"temperature": 0},
        {"top_p": 1.5},
        {"asset": ""},
    ],
)
def test_forecast_rejects_invalid_params(fake, overrides):
    res = client.post("/forecast", json=make_body(**overrides))
    assert res.status_code == 422
    assert res.json()["error"]["code"] == "invalid_request"


@pytest.mark.parametrize(
    "field,value", [("c", "abc"), ("c", "-1"), ("v", "-5"), ("c", "NaN"), ("c", "Infinity")]
)
def test_forecast_rejects_bad_candle_values(fake, field, value):
    candles = make_candles(64)
    candles[5][field] = value
    res = client.post("/forecast", json=make_body(candles=candles))
    assert res.status_code == 422


def test_forecast_rejects_duplicate_timestamps(fake):
    candles = make_candles(64)
    candles[10]["ts"] = candles[9]["ts"]
    res = client.post("/forecast", json=make_body(candles=candles))
    assert res.status_code == 422
