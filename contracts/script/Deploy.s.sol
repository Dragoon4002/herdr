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
import {AgentRegistry} from "../src/AgentRegistry.sol";
import {TaskEscrow, IStaking} from "../src/TaskEscrow.sol";
import {ResolverStaking} from "../src/ResolverStaking.sol";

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
    }

    /// Everything except registry.init (needs ENS parent ownership first).
    function _deployCore(
        IPoolManager pm,
        address ens,
        bytes32 parentNode,
        string memory platSymbol,
        address owner,
        address orchestrator,
        address create2Deployer
    ) internal returns (D memory d) {
        d.pm = pm;
        d.usdc = new MockUSDC();
        d.plat = new PlatformToken(platSymbol, owner);

        bytes memory args = abi.encode(pm, owner);
        (address hookAddr, bytes32 salt) = HookMiner.find(create2Deployer, HOOK_FLAGS, type(AgentHook).creationCode, args);
        d.hook = new AgentHook{salt: salt}(pm, owner);
        require(address(d.hook) == hookAddr, "hook addr");

        d.factory = new AgentTokenFactory(pm, address(d.hook), address(d.usdc), owner);
        d.registry = new AgentRegistry(ens, parentNode, owner);
        d.staking = new ResolverStaking(address(d.plat), address(d.usdc), owner);
        d.escrow = new TaskEscrow(
            pm, address(d.usdc), address(d.plat), address(d.hook), d.registry, IStaking(address(d.staking)), orchestrator, owner
        );

        d.hook.setup(address(d.registry), address(d.escrow), address(d.factory), address(d.staking), address(d.usdc));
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
    address constant SEPOLIA_ENS = 0x00000000000C2E074eC69A0dFb2997BA6C7d2e1e;
    address constant CREATE2 = 0x4e59b44847b379578588920cA78FbF26c0B4956C;

    function run() external {
        uint256 pk = vm.envOr("DEPLOYER_KEY", uint256(0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80));
        address deployer = vm.addr(pk);
        address orchestrator = vm.envOr("ORCHESTRATOR_ADDRESS", deployer);
        string memory parent = vm.envOr("ENS_PARENT_NAME", string("paycall.eth"));
        string memory platSymbol = vm.envOr("PLATFORM_TOKEN_SYMBOL", string("PLAT"));
        address pmAddr = vm.envOr("POOL_MANAGER", SEPOLIA_POOL_MANAGER);
        address ens = vm.envOr("ENS_REGISTRY", SEPOLIA_ENS);
        bytes32 parentNode = vm.ensNamehash(parent);

        vm.startBroadcast(pk);
        D memory d = _deployCore(IPoolManager(pmAddr), ens, parentNode, platSymbol, deployer, orchestrator, CREATE2);
        vm.stopBroadcast();

        // anvil fork only: hand ENS parent to registry by writing ENSRegistry.records[node].owner (slot 0)
        bytes32 slot = keccak256(abi.encode(parentNode, uint256(0)));
        bytes32 val = bytes32(uint256(uint160(address(d.registry))));
        vm.store(ens, slot, val); // local simulation
        vm.rpc(
            "anvil_setStorageAt",
            string.concat('["', vm.toString(ens), '","', vm.toString(slot), '","', vm.toString(val), '"]')
        );

        vm.startBroadcast(pk);
        _finish(d);
        // demo funds: USDC + PLAT to anvil accounts 0..9
        string memory mnemonic = "test test test test test test test test test test test junk";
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
        vm.serializeAddress(k, "poolManager", address(d.pm));
        vm.serializeAddress(k, "ensRegistry", address(d.registry.ens()));
        vm.serializeAddress(k, "orchestrator", orchestrator);
        vm.serializeBytes32(k, "platPoolId", d.factory.poolIdOf(address(d.plat)));
        vm.serializeBytes32(k, "ensParentNode", parentNode);
        vm.serializeUint(k, "startBlock", block.number);
        string memory json = vm.serializeString(k, "ensParent", parent);
        vm.writeJson(json, "./deployments/anvil.json");
        console.log(json);
    }
}
