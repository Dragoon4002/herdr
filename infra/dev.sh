#!/usr/bin/env bash
# Start everything but the client as plain background processes. Logs: .data/logs, pids: .data/pids.
# anvil Sepolia fork -> forge deploy -> relayer bootstrap -> relayer, api, keeper, orchestrator, 3 agents, 3 resolvers (#3 OFFLINE).
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/env.sh
LOGS=.data/logs PIDS=.data/pids
mkdir -p $LOGS; : > $PIDS
rm -f .data/orchestrator.json .data/api.json # fresh fork -> task ids restart; stale state would replay old plans

start() { # name cmd...  (env prefix allowed via env)
  local n=$1; shift
  nohup "$@" >"$LOGS/$n.log" 2>&1 & echo "$! $n" >>$PIDS
}
wait_http() { # url name
  for _ in $(seq 1 60); do curl -sf -o /dev/null "$1" && return 0; sleep 0.5; done
  echo "$2 did not come up; see $LOGS/$2.log"; exit 1
}
rpc_up() { cast block-number --rpc-url "$RPC_URL" >/dev/null 2>&1; }

rpc_up && { echo "something already on $RPC_URL; run 'make down' first"; exit 1; }
echo "anvil: forking $FORK_URL"
start anvil anvil --fork-url "$FORK_URL" --chain-id 31337 --port 8545 --gas-limit 60000000 --code-size-limit 50000 --silent
for _ in $(seq 1 60); do rpc_up && break; sleep 0.5; done
rpc_up || { echo "anvil fork failed; see $LOGS/anvil.log"; exit 1; }

echo "deploy contracts"
(cd contracts && forge build -q && ./script/deploy-anvil.sh >"../$LOGS/deploy.log" 2>&1) || { echo "deploy failed; see $LOGS/deploy.log"; exit 1; }
cp contracts/deployments/anvil.json apps/client/src/deployments.json

(cd agents && bun install --silent) && (cd services/relayer && bun install --silent)
(cd services && go build -o ../bin/ ./cmd/...) || { echo "go build failed"; exit 1; }
echo "relayer bootstrap (8 governed Bloxchain accounts)"
bun services/relayer/src/bootstrap.ts >"$LOGS/bootstrap.log" 2>&1 || { echo "bootstrap failed; see $LOGS/bootstrap.log"; exit 1; }

start relayer bun services/relayer/src/server.ts
start orchestrator bin/orchestrator
start api bin/api
start keeper bin/keeper
for r in researcher analyst writer; do start "$r" env ROLE=$r bun agents/demo/agent.ts; done
for i in 1 2 3; do off=0; [ $i = 3 ] && off=1; start "resolver-$i" env INDEX=$i OFFLINE=$off bun agents/resolver/resolver.ts; done

wait_http localhost:8082/health relayer
wait_http localhost:8080/health api
wait_http localhost:8081/.well-known/agent-card.json orchestrator
for p in 9001 9002 9003 9101 9102 9103; do wait_http localhost:$p/.well-known/agent-card.json "agent :$p"; done
[ -n "${ANTHROPIC_API_KEY:-}" ] || echo "WARN: no ANTHROPIC_API_KEY, Claude calls return stubs"
echo "up. next: make seed  (client: cd apps/client && bun run dev)"
