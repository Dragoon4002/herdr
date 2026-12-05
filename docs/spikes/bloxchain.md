# Spike: Bloxchain on anvil Sepolia fork

Result: works. `@bloxchain/sdk` 2.0.2 / `@bloxchain/contracts` 2.0.0, official catalog createx-v1.1.0 (BasicFactory `0xd0b7fb73518a6f02a06213c909ecb9f410c48da8`), all present on the fork.

- `cloneBlox` from owner EOA, gas 16_777_216: gasUsed ~16.15M on anvil. Catalog says real Sepolia now needs 100M (Glamsterdam repricing, ~76.7M observed) → anvil `--gas-limit 60000000` can't model that; on real Sepolia pass `basicFactorySendGasLimit(network)`.
- Fork chainId 31337 isn't in the catalog → resolve Sepolia (11155111) for addresses, sign with chainId 31337.
- Three locks: guard batch (REGISTER_FUNCTION + ADD_TARGET_TO_WHITELIST) then role batch (CREATE_ROLE, ADD_WALLET, ADD_FUNCTION_TO_ROLE). Both owner-signed meta-txs, broadcast by relayer.
- Custom role signer needs grant on the execution selector AND on handler `requestAndApproveExecution` (handlerForSelectors = itself). Runtime-registered selectors self-reference.
- Sign and execute halves must be different roles (`ConflictingMetaTxPermissions`): operator = SIGN, broadcaster = EXECUTE.
- operationType for registered fn = keccak256(operationName); we use the function name. Built-in `transfer` = `ERC20_TRANSFER`.
- Held path: owner gets EXECUTE_TIME_DELAY_{REQUEST,APPROVE,CANCEL} only; BasicAccount timelock floor is 1 day.
- Demo (`services/relayer/src/demo.ts`): ALLOWED `submitStage` → inner COMPLETED; REJECTED `USDC.transfer(random)` → outer revert `NoPermission(relayer)` (broadcaster has no execute grant on transfer; signer has none either).
- Gotcha: share nothing: another process deploying to the same anvil port re-pointed the ENS parent; use a private port.
