COMPOSE := docker compose -f deploy/docker-compose.yml
WALLET_PKG := github.com/snehendu098/herdr/internal/executor/wallet

.PHONY: test test-short vet fmt importcheck check up down logs forecast-native

test:
	go test ./...

test-short:
	go test -short ./...

vet:
	go vet ./...

fmt:
	@test -z "$$(gofmt -l cmd internal db)" || (gofmt -l cmd internal db; exit 1)

# Key-holding code stays in one service: only executor packages may import the wallet.
importcheck:
	@bad=$$(go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./... | grep '$(WALLET_PKG)' | grep -v '^github.com/snehendu098/herdr/internal/executor' | grep -v '^github.com/snehendu098/herdr/cmd/executor:'); \
	if [ -n "$$bad" ]; then echo "wallet imported outside executor:"; echo "$$bad"; exit 1; fi

check: fmt vet importcheck test

up:
	$(COMPOSE) up -d --build

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

# Runs Kronos on the host so Apple MPS / local CUDA is used; point FORECAST_URL at host.docker.internal:8090.
forecast-native:
	cd forecast && MARKET_DATA_URL=$${MARKET_DATA_URL:-http://localhost:3000/api/marketdata} uv run uvicorn app.main:app --host 0.0.0.0 --port 8090
