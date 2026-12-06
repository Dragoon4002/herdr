import numpy as np
import pytest

from app.config import Settings
from app.models import ForecastRequest
from app.predictor import KronosSampler
from tests.test_api import make_body, make_candles


@pytest.mark.slow
def test_real_kronos_returns_distinct_paths():
    req = ForecastRequest.model_validate(
        make_body(candles=make_candles(128), horizon=6, paths=8)
    )
    sampler = KronosSampler(Settings())
    closes, lows = sampler.sample(req.candles, req.horizon, req.paths, 1.0, 0.9)
    assert closes.shape == lows.shape == (8, 6)
    assert np.isfinite(closes).all()
    assert len(np.unique(closes[:, -1])) > 1
