#!/usr/bin/env bash
# Start orchestrator :8081, demo agents :9001-9003, resolvers :9101-9103 (resolver-3 OFFLINE). Needs deployed contracts + forge build.
# Logs: $LOG_DIR (default .data/logs). Ctrl-C stops all.
set -euo pipefail
cd "$(dirname "$0")/.."
LOG_DIR=${LOG_DIR:-.data/logs}; mkdir -p "$LOG_DIR"
(cd agents && bun install --silent)
[ "${SEED:-1}" = 1 ] && bun agents/seed.ts
trap 'kill 0' EXIT
bun services/orchestrator/server.ts >"$LOG_DIR/orchestrator.log" 2>&1 &
for r in researcher analyst writer; do ROLE=$r bun agents/demo/agent.ts >"$LOG_DIR/$r.log" 2>&1 & done
for i in 1 2 3; do
  off=0; [ "$i" = 3 ] && off=${RESOLVER3_OFFLINE:-1}
  INDEX=$i OFFLINE=$off bun agents/resolver/resolver.ts >"$LOG_DIR/resolver-$i.log" 2>&1 &
done
echo "agents up; logs in $LOG_DIR"
wait
