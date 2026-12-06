from dataclasses import dataclass
from typing import Literal

import numpy as np

UP_THRESHOLD = 0.70
DOWN_THRESHOLD = 0.30

Regime = Literal["up", "down", "choppy"]


@dataclass(frozen=True)
class PathSummary:
    p_up: float
    end_p5: float
    end_p50: float
    end_p95: float
    low_p10: float
    regime: Regime


def classify_regime(p_up: float) -> Regime:
    if p_up >= UP_THRESHOLD:
        return "up"
    if p_up <= DOWN_THRESHOLD:
        return "down"
    return "choppy"


def _validate(closes: np.ndarray, lows: np.ndarray) -> None:
    if closes.ndim != 2 or closes.shape[0] == 0 or closes.shape[1] == 0:
        raise ValueError(f"paths must be a non-empty (paths, horizon) array, got {closes.shape}")
    if lows.shape != closes.shape:
        raise ValueError(f"lows shape {lows.shape} != closes shape {closes.shape}")


def summarize_paths(closes: np.ndarray, lows: np.ndarray, last: float) -> PathSummary:
    _validate(closes, lows)
    ends = closes[:, -1]
    p_up = float(np.mean(ends > last))
    end_p5, end_p50, end_p95 = np.percentile(ends, [5, 50, 95])
    low_p10 = np.percentile(lows.min(axis=1), 10)
    return PathSummary(
        p_up=p_up,
        end_p5=float(end_p5),
        end_p50=float(end_p50),
        end_p95=float(end_p95),
        low_p10=float(low_p10),
        regime=classify_regime(p_up),
    )
