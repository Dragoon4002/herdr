# ENS spike (anvil Sepolia fork)

- ENSv2 / Enhanced Access Control: not on Sepolia (only ENSRegistry `0x00000000000C2E074eC69A0dFb2997BA6C7d2e1e`, NameWrapper, PublicResolver). Using plan fallback.
- Fallback: `AgentRegistry` is itself the resolver for every subname (`addr`, `addr(coinType 60)`, `text`, ERC165). Per-record writes:
  - platform (registry owner, escrow, staking): any key
  - agent owner / runtime key: only `a2a`, `skills`, `version`
- Parent: unwrapped. `script/deploy-anvil.sh` forces `ENSRegistry.records[namehash(parent)].owner = deployer` via `anvil_setStorageAt` (slot 0), then deploy tx `ens.setOwner(parent, registry)`. Registry creates `agents.` `resolvers.` `tasks.` and mints `<label>.agents.<parent>`, `<label>.resolvers.<parent>`, `task-<id>.tasks.<parent>`.
- Real Sepolia: register parent unwrapped to deployer (or unwrap), skip the storage hack; script requires `ens.owner(parent) == deployer`.
- NameWrapper not used (registry owns nodes directly in ENSRegistry). Add when fuses/ERC1155 names needed.
- Verified: `cast resolve-name researcher.agents.paycall.eth` on fork returns agent wallet.
- `forge script` + `vm.rpc("anvil_setStorageAt")` reverts silently after the call; hence the shell pre-step.
