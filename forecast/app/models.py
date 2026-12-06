from datetime import datetime
from decimal import Decimal

from pydantic import BaseModel, Field, field_validator

from app.config import settings

# Kronos normalises per-feature over the context; too few candles give a meaningless scale.
MIN_CANDLES = 32
MAX_REQUEST_CANDLES = 5000
MAX_HORIZON = 256
MAX_PATHS = 500


class Candle(BaseModel):
    ts: datetime
    o: Decimal = Field(gt=0, allow_inf_nan=False)
    h: Decimal = Field(gt=0, allow_inf_nan=False)
    l: Decimal = Field(gt=0, allow_inf_nan=False)  # noqa: E741
    c: Decimal = Field(gt=0, allow_inf_nan=False)
    v: Decimal = Field(ge=0, allow_inf_nan=False)


class ForecastRequest(BaseModel):
    asset: str = Field(min_length=1, max_length=32)
    tf: str = Field(min_length=1, max_length=8)
    candles: list[Candle] = Field(min_length=MIN_CANDLES, max_length=MAX_REQUEST_CANDLES)
    horizon: int = Field(gt=0, le=MAX_HORIZON)
    paths: int = Field(default_factory=lambda: settings.default_paths, gt=0, le=MAX_PATHS)
    temperature: float = Field(default=1.0, gt=0, le=2)
    top_p: float = Field(default=0.9, gt=0, le=1)

    @field_validator("candles")
    @classmethod
    def keep_recent_context(cls, candles: list[Candle]) -> list[Candle]:
        ordered = sorted(candles, key=lambda candle: candle.ts)
        if len({candle.ts for candle in ordered}) != len(ordered):
            raise ValueError("duplicate candle timestamps")
        return ordered[-settings.max_context :]
