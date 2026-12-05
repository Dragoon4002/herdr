# Sourced: load .env (create from example), drop empty vars so code defaults apply (bun also autoloads .env: code uses `||` for defaults).
[ -f .env ] || { cp .env.example .env; echo "created .env from .env.example"; }
set -a; source .env; set +a
for v in $(grep -oE '^[A-Z_][A-Z0-9_]*=$' .env | tr -d =); do unset "$v"; done
FORK_URL=${FORK_URL:-https://ethereum-sepolia-rpc.publicnode.com}
RPC_URL=${RPC_URL:-http://127.0.0.1:8545}
export FORK_URL RPC_URL CHAIN_ID=31337
