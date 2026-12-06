import logging
import secrets
import threading
from contextlib import asynccontextmanager
from typing import Annotated, Any

from fastapi import APIRouter, Depends, FastAPI, Header, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import ValidationError

from app.config import settings
from app.models import ConfigUpdate, ForecastConfig, ForecastRequest, apply_defaults
from app.precompute import Precomputer
from app.predictor import ForecastService, KronosSampler

log = logging.getLogger("uvicorn.error")


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str, headers: dict | None = None):
        self.status, self.code, self.message, self.headers = status, code, message, headers


def load_service() -> ForecastService | None:
    try:
        sampler = KronosSampler(settings)
    except Exception:
        log.exception("kronos model failed to load")
        return None
    model_name = settings.model_id.rsplit("/", 1)[-1]
    log.info("loaded %s on %s", model_name, sampler.device)
    return ForecastService(sampler, model_name, settings.cache_size)


def initial_config() -> ForecastConfig:
    return ForecastConfig(
        paths=settings.default_paths,
        max_context=settings.max_context,
        watchlist=settings.watchlist,
        tf=settings.forecast_tf,
    )


def start_precompute(app: FastAPI, stop: threading.Event) -> Precomputer:
    worker = Precomputer(app.state.service, lambda: app.state.config, settings.market_data_url)
    thread = threading.Thread(
        target=worker.run, args=(stop, settings.refresh_interval), name="precompute", daemon=True
    )
    thread.start()
    return worker


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.service = load_service()
    stop = threading.Event()
    if app.state.service:
        app.state.precomputer = start_precompute(app, stop)
    yield
    stop.set()


def get_service(request: Request) -> Any:
    return getattr(request.app.state, "service", None)


def get_precomputer(request: Request) -> Precomputer | None:
    return getattr(request.app.state, "precomputer", None)


def get_config(request: Request) -> ForecastConfig:
    return request.app.state.config


def get_api_token() -> str | None:
    return settings.api_token


def require_token(
    token: Annotated[str | None, Depends(get_api_token)],
    authorization: Annotated[str, Header()] = "",
) -> None:
    if token is None:
        return
    scheme, _, presented = authorization.partition(" ")
    if scheme != "Bearer" or not secrets.compare_digest(presented.encode(), token.encode()):
        raise ApiError(
            401, "unauthorized", "missing or invalid bearer token", {"WWW-Authenticate": "Bearer"}
        )


Service = Annotated[Any, Depends(get_service)]
Config = Annotated[ForecastConfig, Depends(get_config)]

app = FastAPI(title="herdr-forecast", lifespan=lifespan)
app.state.config = initial_config()
protected = APIRouter(dependencies=[Depends(require_token)])


@app.exception_handler(ApiError)
async def on_api_error(_: Request, exc: ApiError) -> JSONResponse:
    body = {"error": {"code": exc.code, "message": exc.message}}
    return JSONResponse(status_code=exc.status, content=body, headers=exc.headers)


@app.exception_handler(RequestValidationError)
async def on_invalid_request(request: Request, exc: RequestValidationError) -> JSONResponse:
    return await on_api_error(request, ApiError(422, "invalid_request", str(exc.errors())))


@app.get("/health")
def health(service: Service, config: Config) -> JSONResponse:
    body = {
        "service": "forecast",
        "status": "ok" if service else "degraded",
        "checks": {"model": "loaded" if service else "not_loaded"},
        "device": service.device if service else None,
        "config": config.model_dump(mode="json"),
    }
    return JSONResponse(status_code=200 if service else 503, content=body)


@protected.post("/forecast")
def forecast(req: ForecastRequest, service: Service, config: Config) -> Any:
    if service is None:
        raise ApiError(503, "forecast_unavailable", "model not loaded")
    try:
        return service.forecast(apply_defaults(req, config))
    except Exception as exc:
        log.exception("forecast failed for %s %s", req.asset, req.tf)
        raise ApiError(503, "forecast_unavailable", "inference failed") from exc


@protected.get("/forecast/latest")
def latest_forecast(
    asset: str,
    config: Config,
    precomputer: Annotated[Precomputer | None, Depends(get_precomputer)],
    tf: str | None = None,
) -> dict[str, Any]:
    entry = precomputer.latest(asset, tf or config.tf) if precomputer else None
    if entry is None:
        raise ApiError(404, "not_ready", f"no precomputed forecast for {asset} yet")
    return entry


@protected.get("/config")
def read_config(config: Config) -> ForecastConfig:
    return config


@protected.put("/config")
def update_config(update: ConfigUpdate, config: Config, request: Request) -> ForecastConfig:
    merged = config.model_dump() | update.model_dump(exclude_unset=True)
    try:
        request.app.state.config = ForecastConfig.model_validate(merged)
    except ValidationError as exc:
        raise ApiError(422, "invalid_request", str(exc.errors())) from exc
    return request.app.state.config


app.include_router(protected)
