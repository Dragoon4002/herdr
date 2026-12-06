from datetime import timedelta

import pytest
from fastapi.testclient import TestClient

from app.main import app, get_api_token
from app.models import ForecastConfig, tf_to_timedelta
from tests.test_api import fake, make_body, make_candles  # noqa: F401

client = TestClient(app)
DEFAULT_CONFIG = {"paths": 30, "max_context": 256, "watchlist": [], "tf": "1h"}


@pytest.fixture(autouse=True)
def reset_config():
    app.state.config = ForecastConfig.model_validate(DEFAULT_CONFIG)
    yield
    app.dependency_overrides.clear()


def test_get_config_returns_current():
    assert client.get("/config").json() == DEFAULT_CONFIG


def test_put_config_merges_partial_update():
    res = client.put("/config", json={"paths": 50, "watchlist": ["HBAR", "BTC"]})
    assert res.status_code == 200
    expected = DEFAULT_CONFIG | {"paths": 50, "watchlist": ["HBAR", "BTC"]}
    assert res.json() == expected
    assert client.get("/config").json() == expected


def test_forecast_uses_runtime_defaults(fake):  # noqa: F811
    client.put("/config", json={"paths": 12, "max_context": 40})
    client.post("/forecast", json=make_body(candles=make_candles(100)))
    req = fake.requests[0]
    assert req.paths == 12
    assert len(req.candles) == 40


def test_explicit_paths_beat_runtime_default(fake):  # noqa: F811
    client.post("/forecast", json=make_body(paths=7))
    assert fake.requests[0].paths == 7


@pytest.mark.parametrize(
    "body",
    [
        {"paths": 4},
        {"paths": 201},
        {"max_context": 31},
        {"max_context": 513},
        {"tf": "abc"},
        {"tf": "0h"},
        {"watchlist": [""]},
    ],
)
def test_put_config_rejects_out_of_range(body):
    res = client.put("/config", json=body)
    assert res.status_code == 422
    assert res.json()["error"]["code"] == "invalid_request"
    assert client.get("/config").json() == DEFAULT_CONFIG


def test_config_requires_token_when_set():
    app.dependency_overrides[get_api_token] = lambda: "tok"
    assert client.get("/config").status_code == 401
    assert client.put("/config", json={"paths": 50}).status_code == 401
    assert client.get("/config", headers={"Authorization": "Bearer tok"}).status_code == 200


@pytest.mark.parametrize(
    "tf,delta",
    [
        ("1m", timedelta(minutes=1)),
        ("15m", timedelta(minutes=15)),
        ("1h", timedelta(hours=1)),
        ("4h", timedelta(hours=4)),
        ("1d", timedelta(days=1)),
        ("1w", timedelta(weeks=1)),
    ],
)
def test_tf_to_timedelta(tf, delta):
    assert tf_to_timedelta(tf) == delta
