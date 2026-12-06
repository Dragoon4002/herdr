import os
from dataclasses import dataclass


def _env(name: str, default: str) -> str:
    return os.environ.get(name, "").strip() or default


@dataclass(frozen=True)
class Settings:
    model_id: str = "NeoQuasar/Kronos-small"
    tokenizer_id: str = "NeoQuasar/Kronos-Tokenizer-base"
    device: str = "auto"
    default_paths: int = 30
    max_context: int = 256
    cache_size: int = 256
    seed: int | None = None
    watchlist: tuple[str, ...] = ()
    forecast_tf: str = "1h"
    market_data_url: str = "http://marketdata:8082"
    refresh_interval: float = 60.0
    api_token: str | None = None

    @classmethod
    def from_env(cls) -> "Settings":
        base = cls()
        seed = _env("SEED", "")
        return cls(
            model_id=_env("MODEL_ID", base.model_id),
            tokenizer_id=_env("TOKENIZER_ID", base.tokenizer_id),
            device=_env("DEVICE", base.device),
            default_paths=int(_env("DEFAULT_PATHS", str(base.default_paths))),
            max_context=int(_env("MAX_CONTEXT", str(base.max_context))),
            cache_size=int(_env("CACHE_SIZE", str(base.cache_size))),
            seed=int(seed) if seed else None,
            watchlist=tuple(a.strip() for a in _env("WATCHLIST", "").split(",") if a.strip()),
            forecast_tf=_env("FORECAST_TF", base.forecast_tf),
            market_data_url=_env("MARKET_DATA_URL", base.market_data_url).rstrip("/"),
            refresh_interval=float(_env("REFRESH_INTERVAL", str(base.refresh_interval))),
            api_token=_env("FORECAST_API_TOKEN", "") or None,
        )


settings = Settings.from_env()
