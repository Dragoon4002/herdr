from app.config import Settings


def test_defaults_favour_fast_cpu_inference(monkeypatch):
    for name in ("DEFAULT_PATHS", "MAX_CONTEXT", "WATCHLIST", "FORECAST_API_TOKEN", "DEVICE"):
        monkeypatch.delenv(name, raising=False)
    settings = Settings.from_env()
    assert settings.device == "auto"
    assert settings.default_paths == 30
    assert settings.max_context == 256
    assert settings.watchlist == ()
    assert settings.forecast_tf == "1h"
    assert settings.market_data_url == "http://marketdata:8082"
    assert settings.refresh_interval == 60.0
    assert settings.api_token is None


def test_env_overrides(monkeypatch):
    monkeypatch.setenv("DEFAULT_PATHS", "100")
    monkeypatch.setenv("MAX_CONTEXT", "512")
    monkeypatch.setenv("WATCHLIST", " HBAR, BTC ,,ETH ")
    monkeypatch.setenv("REFRESH_INTERVAL", "5")
    monkeypatch.setenv("FORECAST_API_TOKEN", "s3cret")
    settings = Settings.from_env()
    assert settings.default_paths == 100
    assert settings.max_context == 512
    assert settings.watchlist == ("HBAR", "BTC", "ETH")
    assert settings.refresh_interval == 5.0
    assert settings.api_token == "s3cret"
