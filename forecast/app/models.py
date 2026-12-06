import re
from datetime import datetime, timedelta
from decimal import Decimal
from typing import Annotated

from pydantic import BaseModel, ConfigDict, Field, StringConstraints, field_validator

# Kronos normalises per-feature over the context; too few candles give a meaningless scale.
MIN_CANDLES = 32
# Kronos-small was trained with a 512-token context window.
KRONOS_MAX_CONTEXT = 512
MAX_REQUEST_CANDLES = 5000
MAX_HORIZON = 256
MAX_PATHS = 500
MIN_CONFIG_PATHS = 5
MAX_CONFIG_PATHS = 200
MAX_WATCHLIST = 50

TF_PATTERN = re.compile(r"^([1-9]\d*)([mhdw])$")
TF_UNITS = {"m": "minutes", "h": "hours", "d": "days", "w": "weeks"}

Symbol = Annotated[str, StringConstraints(strip_whitespace=True, min_length=1, max_length=32)]


def tf_to_timedelta(tf: str) -> timedelta:
    match = TF_PATTERN.match(tf)
    if match is None:
        raise ValueError(f"unsupported timeframe {tf!r}, expected e.g. 15m, 1h, 1d")
    count, unit = match.groups()
    return timedelta(**{TF_UNITS[unit]: int(count)})


class Candle(BaseModel):
    ts: datetime
    o: Decimal = Field(gt=0, allow_inf_nan=False)
    h: Decimal = Field(gt=0, allow_inf_nan=False)
    l: Decimal = Field(gt=0, allow_inf_nan=False)  # noqa: E741
    c: Decimal = Field(gt=0, allow_inf_nan=False)
    v: Decimal = Field(ge=0, allow_inf_nan=False)


class ForecastRequest(BaseModel):
    asset: Symbol
    tf: str = Field(min_length=1, max_length=8)
    candles: list[Candle] = Field(min_length=MIN_CANDLES, max_length=MAX_REQUEST_CANDLES)
    horizon: int = Field(gt=0, le=MAX_HORIZON)
    paths: int | None = Field(default=None, gt=0, le=MAX_PATHS)
    temperature: float = Field(default=1.0, gt=0, le=2)
    top_p: float = Field(default=0.9, gt=0, le=1)

    @field_validator("candles")
    @classmethod
    def sort_unique(cls, candles: list[Candle]) -> list[Candle]:
        ordered = sorted(candles, key=lambda candle: candle.ts)
        if len({candle.ts for candle in ordered}) != len(ordered):
            raise ValueError("duplicate candle timestamps")
        return ordered


class ForecastConfig(BaseModel):
    model_config = ConfigDict(frozen=True)

    paths: int = Field(ge=MIN_CONFIG_PATHS, le=MAX_CONFIG_PATHS)
    max_context: int = Field(ge=MIN_CANDLES, le=KRONOS_MAX_CONTEXT)
    watchlist: tuple[Symbol, ...] = Field(default=(), max_length=MAX_WATCHLIST)
    tf: str = "1h"

    @field_validator("tf")
    @classmethod
    def known_timeframe(cls, tf: str) -> str:
        tf_to_timedelta(tf)
        return tf


class ConfigUpdate(BaseModel):
    paths: int | None = None
    max_context: int | None = None
    watchlist: list[str] | None = None
    tf: str | None = None


def apply_defaults(req: ForecastRequest, config: ForecastConfig) -> ForecastRequest:
    return req.model_copy(
        update={
            "paths": req.paths or config.paths,
            "candles": req.candles[-config.max_context :],
        }
    )
