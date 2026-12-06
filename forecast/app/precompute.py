import logging
import threading
from collections.abc import Callable
from datetime import UTC, datetime
from typing import Any

import httpx

from app.models import ForecastConfig, ForecastRequest, apply_defaults, tf_to_timedelta

PRECOMPUTE_HORIZON = 24
HISTORY_TIMEOUT_S = 10.0
STALE_AFTER_BARS = 2

log = logging.getLogger("uvicorn.error")


def utc_now() -> datetime:
    return datetime.now(UTC)


def rfc3339(ts: datetime) -> str:
    return ts.astimezone(UTC).isoformat().replace("+00:00", "Z")


class Precomputer:
    def __init__(
        self,
        service: Any,
        get_config: Callable[[], ForecastConfig],
        market_data_url: str,
        clock: Callable[[], datetime] = utc_now,
    ):
        self._service = service
        self._get_config = get_config
        self._http = httpx.Client(base_url=market_data_url, timeout=HISTORY_TIMEOUT_S)
        self._clock = clock
        self._fingerprints: dict[tuple[str, str], tuple] = {}
        self._latest: dict[tuple[str, str], dict[str, Any]] = {}

    def run(self, stop: threading.Event, interval: float) -> None:
        while not stop.is_set():
            self.refresh_once()
            stop.wait(interval)

    def refresh_once(self) -> None:
        config = self._get_config()
        for asset in config.watchlist:
            try:
                self._refresh(asset, config)
            except Exception as exc:
                log.warning("precompute skipped %s %s: %s", asset, config.tf, exc)

    def latest(self, asset: str, tf: str) -> dict[str, Any] | None:
        entry = self._latest.get((asset, tf))
        if entry is None:
            return None
        as_of = entry["as_of"]
        is_stale = self._clock() - as_of > STALE_AFTER_BARS * tf_to_timedelta(tf)
        return entry | {"as_of": rfc3339(as_of), "stale": is_stale}

    def _refresh(self, asset: str, config: ForecastConfig) -> None:
        req = apply_defaults(self._history_request(asset, config.tf), config)
        key = (asset, config.tf)
        fingerprint = (req.candles[-1].ts, config.paths, config.max_context)
        if self._fingerprints.get(key) == fingerprint:
            return
        result = self._service.forecast(req)
        self._latest[key] = result | {"as_of": req.candles[-1].ts}
        self._fingerprints[key] = fingerprint

    def _history_request(self, asset: str, tf: str) -> ForecastRequest:
        res = self._http.get("/history", params={"asset": asset, "tf": tf})
        res.raise_for_status()
        candles = res.json()["candles"]
        return ForecastRequest(asset=asset, tf=tf, candles=candles, horizon=PRECOMPUTE_HORIZON)
