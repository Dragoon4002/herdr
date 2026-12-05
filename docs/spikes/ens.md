# ENS: ENSv2 on Sepolia

`paycall.eth` is an ENSv2 name (ETH registry `0xD4eB…A8B4` ERC-1155 token, owner = deployer). Legacy `ENSRegistry.owner(namehash)` is 0 for it.

Contracts (ensjs `chain.ts`, Sepolia; the contracts-v2 `main` deployment files are a newer, not-yet-live set):
- VerifiableFactory `0xDa70306C98E97eCe36F997a21368e53298572991`
- UserRegistry impl `0x0822d199699f0a9D378617817a1439663234a126` (`initialize((address,uint256)[])`)
- PermissionedResolver impl `0x115eb53F0c60696633855F90b138178Fb40b2b2C` (`initialize((address,uint256)[],bytes[])`, name-based setters `setText(bytes dnsName,…)`, `grantSetterRoles(setterCalldata, account)`)
- ETH registry `0xD4eBcbBdF463C9c45784603Db0dDD499BC44A8B4`, UniversalResolver `0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe`

Layout (`AgentRegistry.init`, all proxies via VerifiableFactory, AgentRegistry holds all roles + every subname token):
- `paycall.eth` subregistry -> UserRegistry P (one owner tx: `ethRegistry.setSubregistry(tokenId, P)`, `infra/ens-init.sh`)
- P: `agents`, `resolvers`, `tasks` -> child UserRegistries, resolver = platform PermissionedResolver
- `<agent>.agents.paycall.eth` -> its own PermissionedResolver. Setter roles are resolver-wide, so one instance per agent scopes the runtime key: owner + runtime get `grantSetterRoles(setText(_, "a2a"|"skills"|"version", _))`; `status`/`reputation` writes revert `EACUnauthorizedAccountRoles`.
- `resolver-N.resolvers.…`, `task-N.tasks.…` on the platform resolver; escrow/staking/orchestrator write through `AgentRegistry.setText(node, …)`.

Reads everywhere go through the UniversalResolver (`resolve(dnsName, text(node,key))`; viem `getEnsText({ universalResolverAddress })`, Go `chain.EnsText`).

Anvil: same code path. The fork carries the v2 contracts and `paycall.eth`; `ens-init.sh` impersonates the name owner for `setSubregistry`.
