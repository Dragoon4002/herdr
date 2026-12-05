#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

RPC_URL=${RPC_URL:-http://127.0.0.1:8545}
DEPLOYER_KEY=${DEPLOYER_KEY:-0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80}
export DEPLOYER_KEY

mkdir -p deployments
forge script script/Deploy.s.sol --rpc-url "$RPC_URL" --broadcast --slow "$@"

# biller (MNEMONIC #17) is outside anvil's 10 prefunded keys
cast rpc anvil_setBalance "$(jq -r .biller "deployments/${DEPLOY_NAME:-anvil}.json")" 0x56BC75E2D63100000 --rpc-url "$RPC_URL" >/dev/null
