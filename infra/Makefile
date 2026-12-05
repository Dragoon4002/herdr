ROOT := $(abspath ..)
SHELL := bash
ENV ?= anvil
DATA = $(ROOT)/.data/$(ENV)
.DEFAULT_GOAL := help

.PHONY: help dev live deploy-live down logs seed check check-live client client-live lightsailctl echo-image
help: ## show this
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

dev: ## anvil fork + deploy + bloxchain bootstrap + relayer, api, keeper, orchestrator, 3 agents, 3 resolvers
	@ENV=$(ENV) $(ROOT)/infra/dev.sh

live: ## same services against Sepolia (SEPOLIA_* in .env, contracts/deployments/sepolia.json), ports +10000
	@ENV=sepolia $(ROOT)/infra/dev.sh

deploy-live: ## one-time Sepolia: deploy, fund keys, bloxchain bootstrap, ENS parent -> registry
	@ENV=sepolia $(ROOT)/infra/deploy-live.sh

down: ## stop everything started by dev (ENV=sepolia make down for live)
	@test -f $(DATA)/pids && awk '{print $$1}' $(DATA)/pids | xargs kill 2>/dev/null; rm -f $(DATA)/pids
	@test -f $(DATA)/pg.container && docker stop $$(cat $(DATA)/pg.container) >/dev/null; rm -f $(DATA)/pg.container; echo down $(ENV)

logs: ## tail all logs (ENV=sepolia for live)
	@tail -n 20 -F $(DATA)/logs/*.log

seed: ## register demo agents + resolvers (ENS, stakes) and create a sample task
	@cd $(ROOT) && ENV=$(ENV) . infra/env.sh && bun agents/seed.ts && bun infra/e2e.ts task

check: ## end-to-end smoke: settle w/ buyback, dispute + slash, bloxchain allowed/rejected
	@cd $(ROOT) && ENV=$(ENV) . infra/env.sh && bun agents/seed.ts && bun infra/e2e.ts check && bun infra/e2e-pg.ts

check-live: ## e2e against Sepolia (real time windows, real LLM)
	@$(MAKE) --no-print-directory check ENV=sepolia

client: ## run the client (not part of dev)
	cd $(ROOT)/apps/client && bun run dev

client-live: ## client on Sepolia: browser wallet, Etherscan links
	cd $(ROOT) && ENV=sepolia . infra/env.sh && cd apps/client && NEXT_PUBLIC_CHAIN=sepolia NEXT_PUBLIC_EXPLORER=https://sepolia.etherscan.io bun run dev

LIGHTSAILCTL_URL = https://s3.us-west-2.amazonaws.com/lightsailctl/latest/$(shell uname -s | tr A-Z a-z)-$(shell uname -m | sed s/x86_64/amd64/)/lightsailctl
$(ROOT)/bin/lightsailctl:
	@mkdir -p $(@D) && curl -fsSLo $@ $(LIGHTSAILCTL_URL) && chmod +x $@ && echo $@

lightsailctl: $(ROOT)/bin/lightsailctl ## download AWS lightsailctl into bin/ (runner pushes local images with it)

echo-image: ## build paycall/echo (linux/amd64): smoke-test hosted agent, bearer-protected echo
	cd $(ROOT)/services && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o $(ROOT)/bin/linux/echo-agent ./cmd/echo-agent
	docker build -q --platform linux/amd64 -t paycall/echo -f $(ROOT)/infra/echo-agent.Dockerfile $(ROOT)/bin/linux
