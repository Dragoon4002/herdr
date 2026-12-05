# Paycall local stack (everything but the client). Plain processes; logs in ../.data/logs.
ROOT := $(abspath ..)
.DEFAULT_GOAL := help

.PHONY: help dev down logs seed check client
help: ## show this
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-8s\033[0m %s\n", $$1, $$2}'

dev: ## anvil fork + deploy + bloxchain bootstrap + relayer, api, keeper, orchestrator, 3 agents, 3 resolvers
	@$(ROOT)/infra/dev.sh

down: ## stop everything started by dev
	@test -f $(ROOT)/.data/pids && awk '{print $$1}' $(ROOT)/.data/pids | xargs kill 2>/dev/null; rm -f $(ROOT)/.data/pids; echo down

logs: ## tail all logs
	@tail -n 20 -F $(ROOT)/.data/logs/*.log

seed: ## register demo agents + resolvers (ENS, stakes) and create a sample task
	@cd $(ROOT) && . infra/env.sh && bun agents/seed.ts && bun infra/e2e.ts task

check: ## end-to-end smoke: settle w/ buyback, dispute + slash, bloxchain allowed/rejected
	@cd $(ROOT) && . infra/env.sh && bun agents/seed.ts && bun infra/e2e.ts check

client: ## run the client (not part of dev)
	cd $(ROOT)/apps/client && bun run dev
