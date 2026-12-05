#!/usr/bin/env bash
# --skip-simulation: gas via eth_estimateGas; Sepolia (Glamsterdam) prices creates ~5x over local revm
# idempotent: skips the deploy if sepolia.json exists, tops up only below FUND_ETH, bootstrap skips minted accounts
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/env.sh
LOGS=$DATA/logs; mkdir -p $LOGS
: "${DEPLOYER_KEY:?SEPOLIA_DEPLOYER_KEY missing}" "${MNEMONIC:?SEPOLIA_MNEMONIC missing}" "${ORCHESTRATOR_ADDRESS:?}"
MAX_GWEI=${MAX_GWEI:-2} FUND_ETH=${FUND_ETH:-0.005}
R="--rpc-url $RPC_URL"
deployer=$(cast wallet address "$DEPLOYER_KEY")
bal() { cast balance "$1" -e $R; }
start_bal=$(bal $deployer)
gwei=$(cast from-wei "$(cast gas-price $R)" gwei)
echo "deployer $deployer $start_bal ETH, gas $gwei gwei"
awk -v g="$gwei" -v m="$MAX_GWEI" 'BEGIN { exit !(g <= m) }' || { echo "gas > $MAX_GWEI gwei; abort"; exit 1; }

if [ ! -f "$DEPLOYMENTS" ]; then
  echo "deploy contracts"
  # script writes the json before broadcasting; keep it only if every tx landed
  (cd contracts && forge build -q && DEPLOY_NAME=sepolia.pending forge script script/Deploy.s.sol $R --broadcast --slow --skip-simulation >"$LOGS/deploy.log" 2>&1) || { echo "deploy failed; see $LOGS/deploy.log"; exit 1; }
  mv contracts/deployments/sepolia.pending.json "$DEPLOYMENTS"
fi

# 0 orchestrator, 1-3 agent owners, 4-6 resolvers, 7 creator, 8 keeper/recovery, 9 relayer; 10-16 operators sign only; 17 biller
for i in $(seq 0 9) 17; do
  a=$(cast wallet address --mnemonic "$MNEMONIC" --mnemonic-index $i)
  awk -v b="$(bal $a)" -v f="$FUND_ETH" 'BEGIN { exit !(b < f / 2) }' || continue
  cast send $R --private-key "$DEPLOYER_KEY" "$a" --value "${FUND_ETH}ether" >/dev/null && echo "  funded #$i $a $FUND_ETH ETH"
done

echo "bloxchain bootstrap"
bun services/relayer/src/bootstrap.ts 2>&1 | tee "$LOGS/bootstrap.log"

infra/ens-init.sh || echo "ENS pending: re-run 'make deploy-live' once $(jq -r .ensParent "$DEPLOYMENTS") is owned by $deployer"
echo "deployer spent $(awk -v a="$start_bal" -v b="$(bal $deployer)" 'BEGIN { printf "%.6f", a - b }') ETH"
