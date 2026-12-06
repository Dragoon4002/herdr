import logging
import secrets
from contextlib import asynccontextmanager
from typing import Annotated, Any

from fastapi import APIRouter, Depends, FastAPI, Header, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from app.config import settings
from app.models import ForecastRequest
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
    log.info("loaded %s on %s", model_name, settings.device)
    return ForecastService(sampler, model_name, settings.cache_size)


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.service = load_service()
    yield


def get_service(request: Request) -> Any:
    return getattr(request.app.state, "service", None)


def get_api_token() -> str | None:
    return settings.api_token


def require_token(
    token: Annotated[str | None, Depends(get_api_token)],
    authorization: Annotated[str, Header()] = "",
) -> None:
    if token is None:
        return
    presented = authorization.removeprefix("Bearer ") if authorization.startswith("Bearer ") else ""
    if not secrets.compare_digest(presented.encode(), token.encode()):
        raise ApiError(
            401, "unauthorized", "missing or invalid bearer token", {"WWW-Authenticate": "Bearer"}
        )


Service = Annotated[Any, Depends(get_service)]

app = FastAPI(title="herdr-forecast", lifespan=lifespan)
protected = APIRouter(dependencies=[Depends(require_token)])


@app.exception_handler(ApiError)
async def on_api_error(_: Request, exc: ApiError) -> JSONResponse:
    body = {"error": {"code": exc.code, "message": exc.message}}
    return JSONResponse(status_code=exc.status, content=body, headers=exc.headers)


@app.exception_handler(RequestValidationError)
async def on_invalid_request(_: Request, exc: RequestValidationError) -> JSONResponse:
    return await on_api_error(_, ApiError(422, "invalid_request", str(exc.errors())))


@app.get("/health")
def health(service: Service) -> JSONResponse:
    if service is None:
        body = {"service": "forecast", "status": "degraded", "checks": {"model": "not_loaded"}}
        return JSONResponse(status_code=503, content=body)
    return JSONResponse({"service": "forecast", "status": "ok", "checks": {"model": "loaded"}})


@protected.post("/forecast")
def forecast(req: ForecastRequest, service: Service) -> Any:
    if service is None:
        raise ApiError(503, "forecast_unavailable", "model not loaded")
    try:
        return service.forecast(req)
    except Exception as exc:
        log.exception("forecast failed for %s %s", req.asset, req.tf)
        raise ApiError(503, "forecast_unavailable", "inference failed") from exc


app.include_router(protected)
