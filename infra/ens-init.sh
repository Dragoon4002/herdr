#!/usr/bin/env bash
# ENSv2: point <parent>.eth's subregistry at AgentRegistry's UserRegistry. The name's owner signs (anvil: impersonated)
set -euo pipefail
cd "$(dirname "$0")/.."
source infra/env.sh
R="--rpc-url $RPC_URL"
j() { jq -r ".$1" "$DEPLOYMENTS"; }
eth=$(j ensEthRegistry) preg=$(j ensParentRegistry) parent=$(j ensParent)
label=${parent%%.*}
tok=$(cast call $R $eth "getTokenId(uint256)(uint256)" "$(cast keccak "$label")" | awk '{print $1}')
owner=$(cast call $R $eth "ownerOf(uint256)(address)" "$tok")
[ "$(cast call $R $eth "getSubregistry(string)(address)" "$label")" = "$preg" ] && { echo "ENS: $parent -> $preg already"; exit 0; }
if [ "$ENV" = anvil ]; then
  cast rpc $R anvil_impersonateAccount "$owner" >/dev/null
  cast rpc $R anvil_setBalance "$owner" 0xde0b6b3a7640000 >/dev/null
  auth="--unlocked --from $owner"
else
  [ "$owner" = "$(cast wallet address "$DEPLOYER_KEY")" ] || { echo "ENS: $parent owned by $owner, not deployer"; exit 1; }
  auth="--private-key $DEPLOYER_KEY"
fi
echo "ENS: $parent subregistry -> $preg"
cast send $R $auth $eth "setSubregistry(uint256,address)" "$tok" "$preg" | awk '/^(transactionHash|status)/ { print "  " $1 " " $2 }'
