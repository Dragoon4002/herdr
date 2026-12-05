#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/env.sh
LOGS=$DATA/logs PIDS=$DATA/pids
mkdir -p $LOGS
[ -s $PIDS ] && { echo "$ENV stack already running ($PIDS); 'make down' first"; exit 1; }
: > $PIDS

start() {
  local n=$1; shift
  nohup "$@" >"$LOGS/$n.log" 2>&1 & echo "$! $n" >>$PIDS
}
wait_http() {
  for _ in $(seq 1 60); do curl -sf -o /dev/null "$1" && return 0; sleep 0.5; done
  echo "$2 did not come up; see $LOGS/$2.log"; exit 1
}
rpc_up() { cast block-number --rpc-url "$RPC_URL" >/dev/null 2>&1; }
A=$((9001 + PORT_OFFSET)) R=$((9101 + PORT_OFFSET))
LOCAL_PG=$([ "$DATABASE_URL" = "$LOCAL_DATABASE_URL" ] && echo 1 || true)
PORTS="${LOCAL_PG:+$PG_PORT }$API_PORT $ORCHESTRATOR_PORT $RELAYER_PORT $RUNNER_PORT $A $((A + 1)) $((A + 2)) $R $((R + 1)) $((R + 2))"
for p in $PORTS; do lsof -iTCP:$p -sTCP:LISTEN -t >/dev/null && { echo "port $p busy (set PORT_OFFSET)"; : > $PIDS; exit 1; }; done
[ "$ENV" = anvil ] && rpc_up && { echo "something already on $RPC_URL; run 'make down' first"; : > $PIDS; exit 1; }

if [ -n "$LOCAL_PG" ]; then
  docker info >/dev/null 2>&1 || { echo "docker daemon not running: start Docker (live: or set DATABASE_URL in .env)"; : > $PIDS; exit 1; }
  echo "postgres: $PG_CONTAINER on :$PG_PORT (data $DATA/pg)"
  mkdir -p "$DATA/pg"
  docker run -d --rm --name $PG_CONTAINER -p 127.0.0.1:$PG_PORT:5432 -v "$DATA/pg:/var/lib/postgresql/data" \
    -e POSTGRES_USER=paycall -e POSTGRES_PASSWORD=paycall -e POSTGRES_DB=paycall postgres:17 >/dev/null
  echo $PG_CONTAINER > $DATA/pg.container
  # TCP: the initdb bootstrap server listens on the unix socket only
  pg_ok() { docker exec $PG_CONTAINER pg_isready -q -h 127.0.0.1 -U paycall -d paycall; }
  for _ in $(seq 1 60); do pg_ok && break; sleep 0.5; done
  pg_ok || { echo "postgres did not come up: docker logs $PG_CONTAINER"; exit 1; }
  # fresh fork -> task ids restart; stale rows would replay old plans
  [ "$ENV" = anvil ] && docker exec $PG_CONTAINER psql -qU paycall -d paycall -c 'drop schema public cascade; create schema public' >/dev/null
fi

if [ "$ENV" = anvil ]; then
  echo "anvil: forking $FORK_URL on :$ANVIL_PORT"
  start anvil anvil --fork-url "$FORK_URL" --chain-id 31337 --port $ANVIL_PORT --gas-limit 60000000 --code-size-limit 50000 --silent
  for _ in $(seq 1 60); do rpc_up && break; sleep 0.5; done
  rpc_up || { echo "anvil fork failed; see $LOGS/anvil.log"; exit 1; }
  echo "deploy contracts"
  (cd contracts && forge build -q && ./script/deploy-anvil.sh >"$LOGS/deploy.log" 2>&1) || { echo "deploy failed; see $LOGS/deploy.log"; exit 1; }
  infra/ens-init.sh >>"$LOGS/deploy.log" 2>&1 || { echo "ENS handover failed; see $LOGS/deploy.log"; exit 1; }
  cp "$DEPLOYMENTS" apps/client/src/deployments.json
else
  [ -f "$DEPLOYMENTS" ] && [ -f "$ACCOUNTS_FILE" ] || { echo "no $DEPLOYMENTS; run 'make deploy-live'"; exit 1; }
  (cd contracts && forge build -q)
fi

(cd agents && bun install --silent) && (cd services/relayer && bun install --silent)
(cd services && go build -o ../bin/ ./cmd/...) || { echo "go build failed"; exit 1; }
if [ "$ENV" = anvil ]; then
  echo "relayer bootstrap (8 governed Bloxchain accounts)"
  bun services/relayer/src/bootstrap.ts >"$LOGS/bootstrap.log" 2>&1 || { echo "bootstrap failed; see $LOGS/bootstrap.log"; exit 1; }
fi

start relayer bun services/relayer/src/server.ts
start orchestrator bin/orchestrator
start api bin/api
start keeper bin/keeper
[ -n "${PAYCALL_ENV_KEY:-}" ] && start runner bin/runner
for r in researcher analyst writer; do start "$r" env ROLE=$r bun agents/demo/agent.ts; done
for i in 1 2 3; do off=0; [ $i = 3 ] && off=1; start "resolver-$i" env INDEX=$i OFFLINE=$off bun agents/resolver/resolver.ts; done

wait_http $RELAYER_URL/health relayer
wait_http $API_URL/health api
[ -n "${PAYCALL_ENV_KEY:-}" ] && wait_http $RUNNER_URL/health runner
wait_http $ORCHESTRATOR_URL/.well-known/agent-card.json orchestrator
for p in $A $((A + 1)) $((A + 2)) $R $((R + 1)) $((R + 2)); do wait_http localhost:$p/.well-known/agent-card.json "agent :$p"; done
[ -n "${LLM_API_KEY:-}" ] || echo "WARN: no LLM_API_KEY, LLM calls return stubs"
echo "$ENV up. next: make seed / make check (ENV=$ENV)"
