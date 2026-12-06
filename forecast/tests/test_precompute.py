import json
import threading
from datetime import UTC, datetime, timedelta
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

import pytest
from fastapi.testclient import TestClient

from app.main import app, get_api_token, get_precomputer
from app.models import ForecastConfig
from app.precompute import Precomputer
from tests.test_api import make_candles

START = datetime(2026, 1, 1, tzinfo=UTC)


class FakeMarketData:
    def __init__(self):
        self.candles = {}
        self.failing = set()
        self.requests = []

    def serve(self):
        market = self

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                query = parse_qs(urlparse(self.path).query)
                asset, tf = query["asset"][0], query["tf"][0]
                market.requests.append((urlparse(self.path).path, asset, tf))
                if asset in market.failing or asset not in market.candles:
                    self.send_response(502)
                    self.end_headers()
                    return
                body = json.dumps({"asset": asset, "tf": tf, "candles": market.candles[asset]})
                self.send_response(200)
                self.send_header("content-type", "application/json")
                self.end_headers()
                self.wfile.write(body.encode())

            def log_message(self, *_):
                pass

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
        return server


class FakeService:
    def __init__(self):
        self.requests = []

    def forecast(self, req):
        self.requests.append(req)
        return {"p_up": 0.8, "regime": "up", "paths_used": req.paths}


class Clock:
    def __init__(self, now):
        self.now = now

    def __call__(self):
        return self.now


@pytest.fixture
def market():
    fake = FakeMarketData()
    server = fake.serve()
    fake.url = f"http://127.0.0.1:{server.server_address[1]}"
    yield fake
    server.shutdown()


def make_config(**overrides):
    base = {"paths": 30, "max_context": 64, "watchlist": ("HBAR", "BTC"), "tf": "1h"}
    return ForecastConfig.model_validate(base | overrides)


def last_ts(candles):
    return datetime.fromisoformat(candles[-1]["ts"])


@pytest.fixture
def setup(market):
    market.candles = {"HBAR": make_candles(100), "BTC": make_candles(80, start_px=50)}
    state = {"config": make_config()}
    service = FakeService()
    clock = Clock(last_ts(market.candles["HBAR"]) + timedelta(minutes=30))
    worker = Precomputer(service, lambda: state["config"], market.url, clock=clock)
    return worker, service, state, clock


def test_refresh_forecasts_every_watchlist_asset(setup, market):
    worker, service, _, _ = setup
    worker.refresh_once()
    assert [r.asset for r in service.requests] == ["HBAR", "BTC"]
    assert market.requests[0] == ("/history", "HBAR", "1h")
    hbar = worker.latest("HBAR", "1h")
    assert hbar["p_up"] == 0.8
    assert hbar["as_of"] == "2026-01-05T03:00:00Z"
    assert hbar["stale"] is False


def test_requests_use_runtime_config(setup):
    worker, service, _, _ = setup
    worker.refresh_once()
    req = service.requests[0]
    assert req.paths == 30
    assert len(req.candles) == 64
    assert req.horizon == 24


def test_skips_when_last_candle_unchanged(setup):
    worker, service, _, _ = setup
    worker.refresh_once()
    worker.refresh_once()
    assert len(service.requests) == 2


def test_recomputes_on_new_candle(setup, market):
    worker, service, _, _ = setup
    worker.refresh_once()
    market.candles["HBAR"] = make_candles(101)
    worker.refresh_once()
    assert [r.asset for r in service.requests] == ["HBAR", "BTC", "HBAR"]


def test_recomputes_when_config_changes(setup):
    worker, service, state, _ = setup
    worker.refresh_once()
    state["config"] = make_config(paths=50)
    worker.refresh_once()
    assert len(service.requests) == 4
    assert service.requests[-1].paths == 50


def test_market_data_failure_skips_asset_and_keeps_going(setup, market):
    worker, service, _, _ = setup
    market.failing.add("HBAR")
    worker.refresh_once()
    assert [r.asset for r in service.requests] == ["BTC"]
    assert worker.latest("HBAR", "1h") is None


def test_market_data_down_does_not_raise(market):
    service = FakeService()
    worker = Precomputer(service, make_config, "http://127.0.0.1:9", clock=Clock(START))
    worker.refresh_once()
    assert service.requests == []


def test_too_short_history_is_skipped(setup, market):
    worker, service, _, _ = setup
    market.candles["HBAR"] = make_candles(5)
    worker.refresh_once()
    assert [r.asset for r in service.requests] == ["BTC"]


def test_latest_marks_stale_after_two_bars(setup, market):
    worker, _, _, clock = setup
    worker.refresh_once()
    clock.now = last_ts(market.candles["HBAR"]) + timedelta(hours=2, seconds=1)
    assert worker.latest("HBAR", "1h")["stale"] is True


def test_latest_unknown_asset_is_none(setup):
    worker, _, _, _ = setup
    worker.refresh_once()
    assert worker.latest("ETH", "1h") is None
    assert worker.latest("HBAR", "4h") is None


def test_run_loop_stops_on_event(setup):
    worker, service, _, _ = setup
    stop = threading.Event()
    thread = threading.Thread(target=worker.run, args=(stop, 0.01))
    thread.start()
    stop.set()
    thread.join(timeout=2)
    assert not thread.is_alive()


client = TestClient(app)


@pytest.fixture
def api_worker(setup):
    worker = setup[0]
    app.dependency_overrides[get_precomputer] = lambda: worker
    yield worker
    app.dependency_overrides.clear()


def test_latest_endpoint_not_ready(api_worker):
    res = client.get("/forecast/latest", params={"asset": "HBAR", "tf": "1h"})
    assert res.status_code == 404
    assert res.json()["error"]["code"] == "not_ready"


def test_latest_endpoint_returns_precomputed(api_worker):
    api_worker.refresh_once()
    res = client.get("/forecast/latest", params={"asset": "HBAR"})
    assert res.status_code == 200
    assert res.json()["as_of"] == "2026-01-05T03:00:00Z"
    assert res.json()["stale"] is False


def test_latest_endpoint_without_worker():
    app.dependency_overrides[get_precomputer] = lambda: None
    res = client.get("/forecast/latest", params={"asset": "HBAR"})
    app.dependency_overrides.clear()
    assert res.status_code == 404


def test_latest_endpoint_requires_token_when_set(api_worker):
    app.dependency_overrides[get_api_token] = lambda: "tok"
    assert client.get("/forecast/latest", params={"asset": "HBAR"}).status_code == 401
