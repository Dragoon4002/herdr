import pytest
from fastapi.testclient import TestClient

from app.main import app, get_api_token, get_service
from tests.test_api import FakeService, make_body

TOKEN = "s3cret-token"
client = TestClient(app)


@pytest.fixture
def secured():
    app.dependency_overrides[get_service] = FakeService
    app.dependency_overrides[get_api_token] = lambda: TOKEN
    yield
    app.dependency_overrides.clear()


@pytest.fixture
def open_access():
    app.dependency_overrides[get_service] = FakeService
    app.dependency_overrides[get_api_token] = lambda: None
    yield
    app.dependency_overrides.clear()


def post_forecast(headers=None):
    return client.post("/forecast", json=make_body(), headers=headers or {})


def test_health_never_requires_token(secured):
    assert client.get("/health").status_code == 200


@pytest.mark.parametrize(
    "headers",
    [None, {"Authorization": "Bearer wrong"}, {"Authorization": TOKEN}, {"Authorization": ""}],
)
def test_rejects_missing_or_wrong_token(secured, headers):
    res = post_forecast(headers)
    assert res.status_code == 401
    assert res.json()["error"]["code"] == "unauthorized"
    assert res.headers["www-authenticate"] == "Bearer"


def test_accepts_valid_token(secured):
    assert post_forecast({"Authorization": f"Bearer {TOKEN}"}).status_code == 200


def test_no_token_configured_allows_anonymous(open_access):
    assert post_forecast().status_code == 200
