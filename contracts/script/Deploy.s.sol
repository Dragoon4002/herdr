// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {Script, console} from "forge-std/Script.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {Hooks} from "@uniswap/v4-core/src/libraries/Hooks.sol";
import {HookMiner} from "@uniswap/v4-periphery/test/shared/HookMiner.sol";
import {MockUSDC} from "../src/MockUSDC.sol";
import {PlatformToken} from "../src/PlatformToken.sol";
import {AgentHook} from "../src/AgentHook.sol";
import {AgentTokenFactory} from "../src/AgentTokenFactory.sol";
import {AgentRegistry, EnsV2} from "../src/AgentRegistry.sol";
import {TaskEscrow, IStaking} from "../src/TaskEscrow.sol";
import {ResolverStaking} from "../src/ResolverStaking.sol";
import {Billing} from "../src/Billing.sol";

/// Shared by tests (local PoolManager + mock ENS) and the anvil Sepolia-fork deploy.
contract Deployer {
    uint160 constant HOOK_FLAGS = uint160(
        Hooks.BEFORE_SWAP_FLAG | Hooks.AFTER_SWAP_FLAG | Hooks.AFTER_SWAP_RETURNS_DELTA_FLAG
            | Hooks.BEFORE_ADD_LIQUIDITY_FLAG | Hooks.BEFORE_REMOVE_LIQUIDITY_FLAG
    );
    uint256 constant PLAT_POOL_SEED = 1_000_000 ether;

    struct D {
        IPoolManager pm;
        MockUSDC usdc;
        PlatformToken plat;
        AgentHook hook;
        AgentTokenFactory factory;
        AgentRegistry registry;
        TaskEscrow escrow;
        ResolverStaking staking;
        Billing billing;
    }

    function _deployCore(
        IPoolManager pm,
        EnsV2 memory ens,
        string memory parentLabel,
        string memory platSymbol,
        address owner,
        address orchestrator,
        address biller,
        address create2Deployer,
        uint256 approvalWindow,
        uint256 rulingWindow
    ) internal returns (D memory d) {
        d.pm = pm;
        d.usdc = new MockUSDC();
        d.plat = new PlatformToken(platSymbol, owner);

        bytes memory args = abi.encode(pm, owner);
        (address hookAddr, bytes32 salt) = HookMiner.find(create2Deployer, HOOK_FLAGS, type(AgentHook).creationCode, args);
        d.hook = new AgentHook{salt: salt}(pm, owner);
        require(address(d.hook) == hookAddr, "hook addr");

        d.factory = new AgentTokenFactory(pm, address(d.hook), address(d.usdc), owner);
        d.registry = new AgentRegistry(ens, parentLabel, owner);
        d.staking = new ResolverStaking(address(d.plat), address(d.usdc), owner, rulingWindow);
        d.escrow = new TaskEscrow(
            pm, address(d.usdc), address(d.plat), address(d.hook), d.registry, IStaking(address(d.staking)), orchestrator, owner, approvalWindow
        );

        d.billing = new Billing(pm, address(d.usdc), address(d.hook), d.registry, biller, owner);

        d.hook.setup(
            address(d.registry), address(d.escrow), address(d.billing), address(d.factory), address(d.staking), address(d.usdc)
        );
        d.factory.setRegistry(address(d.registry));
        d.staking.setEscrow(address(d.escrow));
    }

    function _finish(D memory d) internal {
        d.registry.init(address(d.factory), address(d.escrow), address(d.staking));
        d.plat.mint(d.plat.owner(), PLAT_POOL_SEED);
        d.plat.approve(address(d.factory), PLAT_POOL_SEED);
        d.factory.launch(address(d.plat), PLAT_POOL_SEED);
    }
}

contract Deploy is Script, Deployer {
    address constant SEPOLIA_POOL_MANAGER = 0xE03A1074c86CFeDd5C142C4F04F1a1536e203543;
    // ENSv2 Sepolia (ensjs chain.ts); anvil forks the same contracts
    address constant V2_FACTORY = 0xDa70306C98E97eCe36F997a21368e53298572991;
    address constant V2_USER_REGISTRY = 0x0822d199699f0a9D378617817a1439663234a126;
    address constant V2_RESOLVER = 0x115eb53F0c60696633855F90b138178Fb40b2b2C;
    address constant V2_ETH_REGISTRY = 0xD4eBcbBdF463C9c45784603Db0dDD499BC44A8B4;
    address constant V2_UNIVERSAL_RESOLVER = 0xeEeEEEeE14D718C2B47D9923Deab1335E144EeEe;
    address constant CREATE2 = 0x4e59b44847b379578588920cA78FbF26c0B4956C;

    function run() external {
        uint256 pk = vm.envOr("DEPLOYER_KEY", uint256(0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80));
        address deployer = vm.addr(pk);
        address orchestrator = vm.envOr("ORCHESTRATOR_ADDRESS", deployer);
        string memory parent = vm.envOr("ENS_PARENT_NAME", string("paycall.eth"));
        string memory platSymbol = vm.envOr("PLATFORM_TOKEN_SYMBOL", string("PLAT"));
        address pmAddr = vm.envOr("POOL_MANAGER", SEPOLIA_POOL_MANAGER);
        bytes32 parentNode = vm.ensNamehash(parent);
        EnsV2 memory ens = EnsV2(V2_FACTORY, V2_USER_REGISTRY, V2_RESOLVER, V2_ETH_REGISTRY);
        string memory parentLabel = vm.split(parent, ".")[0];

        string memory mnemonic = vm.envOr("MNEMONIC", string("test test test test test test test test test test test junk"));
        // MNEMONIC index 17: first free after operators 10-16
        address biller = vm.envOr("BILLER_ADDRESS", vm.addr(vm.deriveKey(mnemonic, 17)));

        vm.startBroadcast(pk);
        D memory d = _deployCore(
            IPoolManager(pmAddr), ens, parentLabel, platSymbol, deployer, orchestrator, biller, CREATE2,
            vm.envOr("APPROVAL_WINDOW", uint256(1 days)), vm.envOr("RULING_WINDOW", uint256(1 days))
        );
        if (orchestrator != deployer) d.registry.setWriter(orchestrator, true);
        _finish(d);
        for (uint32 i; i < 10; i++) {
            address a = vm.addr(vm.deriveKey(mnemonic, i));
            d.usdc.mint(a, 1_000_000e6);
            d.plat.mint(a, 1000 ether);
        }
        vm.stopBroadcast();

        _write(d, parent, parentNode, orchestrator);
    }

    function _write(D memory d, string memory parent, bytes32 parentNode, address orchestrator) internal {
        string memory k = "d";
        vm.serializeUint(k, "chainId", block.chainid);
        vm.serializeAddress(k, "usdc", address(d.usdc));
        vm.serializeAddress(k, "plat", address(d.plat));
        vm.serializeAddress(k, "registry", address(d.registry));
        vm.serializeAddress(k, "tokenFactory", address(d.factory));
        vm.serializeAddress(k, "hook", address(d.hook));
        vm.serializeAddress(k, "escrow", address(d.escrow));
        vm.serializeAddress(k, "staking", address(d.staking));
        vm.serializeAddress(k, "billing", address(d.billing));
        vm.serializeAddress(k, "biller", d.billing.biller());
        vm.serializeAddress(k, "poolManager", address(d.pm));
        vm.serializeAddress(k, "universalResolver", V2_UNIVERSAL_RESOLVER);
        vm.serializeAddress(k, "ensEthRegistry", d.registry.ethRegistry());
        vm.serializeAddress(k, "ensParentRegistry", address(d.registry.parentRegistry()));
        vm.serializeAddress(k, "orchestrator", orchestrator);
        vm.serializeBytes32(k, "platPoolId", d.factory.poolIdOf(address(d.plat)));
        vm.serializeBytes32(k, "ensParentNode", parentNode);
        vm.serializeUint(k, "startBlock", block.number);
        string memory json = vm.serializeString(k, "ensParent", parent);
        vm.writeJson(json, string.concat("./deployments/", vm.envOr("DEPLOY_NAME", string("anvil")), ".json"));
        console.log(json);
    }
}
