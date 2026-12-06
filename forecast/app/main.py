import logging
from contextlib import asynccontextmanager
from typing import Annotated, Any

from fastapi import Depends, FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from app.config import settings
from app.models import ForecastRequest
from app.predictor import ForecastService, KronosSampler

log = logging.getLogger("uvicorn.error")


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


app = FastAPI(title="herdr-forecast", lifespan=lifespan)


def error_response(status: int, code: str, message: str) -> JSONResponse:
    return JSONResponse(status_code=status, content={"error": {"code": code, "message": message}})


@app.exception_handler(RequestValidationError)
async def on_invalid_request(_: Request, exc: RequestValidationError) -> JSONResponse:
    return error_response(422, "invalid_request", str(exc.errors()))


def get_service(request: Request) -> Any:
    return getattr(request.app.state, "service", None)


Service = Annotated[Any, Depends(get_service)]


@app.get("/health")
def health(service: Service) -> JSONResponse:
    if service is None:
        body = {"service": "forecast", "status": "degraded", "checks": {"model": "not_loaded"}}
        return JSONResponse(status_code=503, content=body)
    return JSONResponse({"service": "forecast", "status": "ok", "checks": {"model": "loaded"}})


@app.post("/forecast")
def forecast(req: ForecastRequest, service: Service) -> Any:
    if service is None:
        return error_response(503, "forecast_unavailable", "model not loaded")
    try:
        return service.forecast(req)
    except Exception:
        log.exception("forecast failed for %s %s", req.asset, req.tf)
        return error_response(503, "forecast_unavailable", "inference failed")
