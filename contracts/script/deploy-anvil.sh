#!/usr/bin/env bash
# Deploy Paycall to an anvil Sepolia fork. Writes deployments/anvil.json.
# anvil --fork-url https://ethereum-sepolia-rpc.publicnode.com --chain-id 31337 --gas-limit 60000000 --code-size-limit 50000
set -euo pipefail
cd "$(dirname "$0")/.."

RPC_URL=${RPC_URL:-http://127.0.0.1:8545}
DEPLOYER_KEY=${DEPLOYER_KEY:-0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80}
ENS_PARENT_NAME=${ENS_PARENT_NAME:-paycall.eth}
ENS_REGISTRY=${ENS_REGISTRY:-0x00000000000C2E074eC69A0dFb2997BA6C7d2e1e}
export DEPLOYER_KEY ENS_PARENT_NAME ENS_REGISTRY

# fork-only: force ENSRegistry.records[namehash(parent)].owner (slot 0) = deployer
deployer=$(cast wallet address "$DEPLOYER_KEY")
node=$(cast namehash "$ENS_PARENT_NAME")
slot=$(cast keccak "$(cast concat-hex "$node" 0x0000000000000000000000000000000000000000000000000000000000000000)")
cast rpc --rpc-url "$RPC_URL" anvil_setStorageAt "$ENS_REGISTRY" "$slot" "$(cast abi-encode 'f(address)' "$deployer")" >/dev/null

mkdir -p deployments
forge script script/Deploy.s.sol --rpc-url "$RPC_URL" --broadcast --slow "$@"
