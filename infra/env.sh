# sourced (bash); unset empty vars so code defaults apply. ENV=anvil (default) | sepolia
[ -f .env ] || { cp .env.example .env; echo "created .env from .env.example"; }
set -a; source .env; set +a
for v in $(grep -oE '^[A-Z_][A-Z0-9_]*=$' .env | tr -d =); do unset "$v"; done
ENV=${ENV:-anvil}
if [ "$ENV" = sepolia ]; then
  # SEPOLIA_X in .env overrides X
  for v in $(compgen -v SEPOLIA_); do export "${v#SEPOLIA_}=${!v}"; done
  : "${RPC_URL:?SEPOLIA_RPC_URL missing in .env}"
  export CHAIN_ID=11155111 DEPLOY_NAME=sepolia PORT_OFFSET=${PORT_OFFSET:-10000}
  export APPROVAL_WINDOW=${APPROVAL_WINDOW:-300} RULING_WINDOW=${RULING_WINDOW:-300}
else
  FORK_URL=${FORK_URL:-https://ethereum-sepolia-rpc.publicnode.com}
  PORT_OFFSET=${PORT_OFFSET:-0}
  export FORK_URL CHAIN_ID=31337 DEPLOY_NAME=anvil PORT_OFFSET ANVIL_PORT=$((8545 + PORT_OFFSET))
  export RPC_URL=http://127.0.0.1:$ANVIL_PORT
fi
export ENV DATA=$PWD/.data/$ENV
export DEPLOYMENTS=$PWD/contracts/deployments/$DEPLOY_NAME.json ACCOUNTS_FILE=$PWD/contracts/deployments/$DEPLOY_NAME.accounts.json
export API_PORT=$((8080 + PORT_OFFSET)) ORCHESTRATOR_PORT=$((8081 + PORT_OFFSET)) RELAYER_PORT=$((8082 + PORT_OFFSET)) RUNNER_PORT=$((8083 + PORT_OFFSET))
export API_URL=http://127.0.0.1:$API_PORT ORCHESTRATOR_URL=http://127.0.0.1:$ORCHESTRATOR_PORT RELAYER_URL=http://127.0.0.1:$RELAYER_PORT RUNNER_URL=http://127.0.0.1:$RUNNER_PORT
export SANDBOX_PREFIX=${SANDBOX_PREFIX:-paycall-$ENV$PORT_OFFSET-s}
export PG_CONTAINER=paycall-pg-$PORT_OFFSET PG_PORT=$((5432 + PORT_OFFSET))
export LOCAL_DATABASE_URL=postgres://paycall:paycall@127.0.0.1:$PG_PORT/paycall?sslmode=disable
# anvil = fresh fork each run -> always the local throwaway DB, never a shared one
[ "$ENV" = anvil ] && DATABASE_URL=$LOCAL_DATABASE_URL
export DATABASE_URL=${DATABASE_URL:-$LOCAL_DATABASE_URL}
