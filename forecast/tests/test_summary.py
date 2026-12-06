import numpy as np
import pytest

from app.summary import classify_regime, summarize_paths


def flat_paths(end_values, horizon=5):
    return np.array([[end] * horizon for end in end_values], dtype=float)


def test_p_up_counts_paths_ending_strictly_above_last():
    closes = flat_paths([1.1, 1.2, 0.9, 1.0])
    summary = summarize_paths(closes, closes, last=1.0)
    assert summary.p_up == 0.5


def test_p_up_uses_final_step_only():
    closes = np.array([[2.0, 2.0, 0.5], [0.5, 0.5, 1.5]])
    summary = summarize_paths(closes, closes, last=1.0)
    assert summary.p_up == 0.5


def test_end_percentiles_over_final_closes():
    closes = flat_paths(np.arange(1, 102, dtype=float))
    summary = summarize_paths(closes, closes, last=50.0)
    assert summary.end_p5 == pytest.approx(6.0)
    assert summary.end_p50 == pytest.approx(51.0)
    assert summary.end_p95 == pytest.approx(96.0)


def test_low_p10_is_tenth_percentile_of_per_path_minimum_low():
    path_minimums = np.arange(1, 102, dtype=float)
    closes = np.full((101, 3), 200.0)
    lows = np.column_stack([path_minimums + 5, path_minimums, path_minimums + 9])
    summary = summarize_paths(closes, lows, last=150.0)
    assert summary.low_p10 == pytest.approx(11.0)


def test_single_path():
    closes = np.array([[1.0, 0.8, 1.3]])
    lows = np.array([[0.9, 0.7, 1.2]])
    summary = summarize_paths(closes, lows, last=1.0)
    assert summary.p_up == 1.0
    assert summary.end_p5 == summary.end_p50 == summary.end_p95 == pytest.approx(1.3)
    assert summary.low_p10 == pytest.approx(0.7)
    assert summary.regime == "up"


def test_thirty_default_paths_resolve_regime_threshold():
    closes = flat_paths([1.5] * 21 + [0.5] * 9)
    summary = summarize_paths(closes, closes, last=1.0)
    assert summary.p_up == pytest.approx(0.7)
    assert summary.regime == "up"
    assert summary.end_p5 == pytest.approx(0.5)
    assert summary.end_p95 == pytest.approx(1.5)


def test_regime_reported_from_p_up():
    closes = flat_paths([0.5] * 8 + [1.5] * 2)
    assert summarize_paths(closes, closes, last=1.0).regime == "down"


@pytest.mark.parametrize(
    "p_up,regime",
    [
        (1.0, "up"),
        (0.70, "up"),
        (0.69, "choppy"),
        (0.5, "choppy"),
        (0.31, "choppy"),
        (0.30, "down"),
        (0.0, "down"),
    ],
)
def test_classify_regime_thresholds(p_up, regime):
    assert classify_regime(p_up) == regime


@pytest.mark.parametrize(
    "closes,lows",
    [
        (np.empty((0, 5)), np.empty((0, 5))),
        (np.empty((3, 0)), np.empty((3, 0))),
        (np.ones(5), np.ones(5)),
        (np.ones((3, 5)), np.ones((3, 4))),
    ],
)
def test_rejects_malformed_paths(closes, lows):
    with pytest.raises(ValueError):
        summarize_paths(closes, lows, last=1.0)
