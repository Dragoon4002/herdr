#!/usr/bin/env bash
# Prints PriceOracle.forcePrices calldata with live Hyperliquid prices (8 dp) for every non-stable token.
# Usage: cast send <oracle> $(script/prices.sh [deployments.json]) --rpc-url $HEDERA_TESTNET_RPC --private-key $HEDERA_TESTNET_OPERATOR_KEY --legacy
set -euo pipefail

deployments="${1:-${HERDR_DEPLOYMENTS:-$(dirname "$0")/../deployments/testnet.json}}"
hl() { curl -fsS -X POST https://api.hyperliquid.xyz/info -H 'content-type: application/json' -d "$1"; }

mids=$(hl '{"type":"allMids"}')
xyz=$(hl '{"type":"metaAndAssetCtxs","dex":"xyz"}' | jq '[.[0].universe, .[1]] | transpose | map({(.[0].name): .[1].markPx}) | add')
book=$(jq -s 'add' <(echo "$mids") <(echo "$xyz"))

addrs=()
pxs=()
while IFS=$'\t' read -r addr source; do
  px=$(jq -r --arg s "$source" '.[$s] // empty' <<<"$book")
  [[ -z "$px" ]] && { echo "no price for $source" >&2; exit 1; }
  addrs+=("$addr")
  pxs+=("$(cast parse-units "$(awk -v p="$px" 'BEGIN { printf "%.8f", p }')" 8)")
done < <(jq -r '.tokens[] | select(.kind != "stable") | [.address, .source] | @tsv' "$deployments")

join() { local IFS=,; echo "[$*]"; }
cast calldata "forcePrices(address[],uint256[])" "$(join "${addrs[@]}")" "$(join "${pxs[@]}")"
