import os
from dataclasses import dataclass


def _optional_int(name: str) -> int | None:
    raw = os.environ.get(name, "").strip()
    return int(raw) if raw else None


@dataclass(frozen=True)
class Settings:
    model_id: str = os.environ.get("MODEL_ID", "NeoQuasar/Kronos-small")
    tokenizer_id: str = os.environ.get("TOKENIZER_ID", "NeoQuasar/Kronos-Tokenizer-base")
    device: str = os.environ.get("DEVICE", "cpu")
    default_paths: int = int(os.environ.get("DEFAULT_PATHS", "100"))
    max_context: int = int(os.environ.get("MAX_CONTEXT", "512"))
    cache_size: int = int(os.environ.get("CACHE_SIZE", "256"))
    seed: int | None = _optional_int("SEED")


settings = Settings()
