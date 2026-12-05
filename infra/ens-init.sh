#!/usr/bin/env bash
# live ENS: hand the parent name to AgentRegistry (wrapped -> unwrap first). exit 1 = deployer doesn't own it yet
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/env.sh
R="--rpc-url $RPC_URL"
NAME_WRAPPER=${NAME_WRAPPER:-0x0635513f179D50A207757E05759CbD106d7dFcE8}
j() { jq -r ".$1" "$DEPLOYMENTS"; }
ens=$(j ensRegistry) registry=$(j registry) parent=$(j ensParent)
node=$(cast namehash "$parent")
deployer=$(cast wallet address "$DEPLOYER_KEY")
tx() { cast send $R --private-key "$DEPLOYER_KEY" "$@" | awk '/^transactionHash/ { print "  tx " $2 }'; }
owner() { cast call $R "$ens" "owner(bytes32)(address)" "$node"; }

[ "$(cast call $R "$registry" "factory()(address)")" != 0x0000000000000000000000000000000000000000 ] && { echo "ENS: $parent already on registry $registry"; exit 0; }
o=$(owner)
if [ "$o" = "$NAME_WRAPPER" ] && [ "$(cast call $R $NAME_WRAPPER "ownerOf(uint256)(address)" "$node")" = "$deployer" ]; then
  echo "ENS: unwrap $parent"
  tx $NAME_WRAPPER "unwrapETH2LD(bytes32,address,address)" "$(cast keccak "${parent%%.*}")" "$deployer" "$deployer"
  o=$(owner)
fi
[ "$o" = "$deployer" ] || { echo "ENS: $parent registry owner $o, not deployer"; exit 1; }
echo "ENS: $parent -> registry $registry"
tx "$ens" "setOwner(bytes32,address)" "$node" "$registry"
tx "$registry" "init(address,address,address)" "$(j tokenFactory)" "$(j escrow)" "$(j staking)"
