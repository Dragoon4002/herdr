import logging
from typing import Annotated, Any

from fastapi import Depends, FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from app.models import ForecastRequest

log = logging.getLogger("forecast")

app = FastAPI(title="herdr-forecast")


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
    return service.forecast(req)
