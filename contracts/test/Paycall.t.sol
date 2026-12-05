// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {Test, Vm} from "forge-std/Test.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {PoolManager} from "@uniswap/v4-core/src/PoolManager.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {PoolSwapTest} from "@uniswap/v4-core/src/test/PoolSwapTest.sol";
import {TickMath} from "@uniswap/v4-core/src/libraries/TickMath.sol";
import {StateLibrary} from "@uniswap/v4-core/src/libraries/StateLibrary.sol";
import {PoolKey} from "@uniswap/v4-core/src/types/PoolKey.sol";
import {PoolIdLibrary} from "@uniswap/v4-core/src/types/PoolId.sol";
import {BalanceDelta} from "@uniswap/v4-core/src/types/BalanceDelta.sol";
import {ModifyLiquidityParams, SwapParams} from "@uniswap/v4-core/src/types/PoolOperation.sol";
import {Deployer} from "../script/Deploy.s.sol";
import {AgentHook} from "../src/AgentHook.sol";
import {AgentRegistry} from "../src/AgentRegistry.sol";
import {TaskEscrow} from "../src/TaskEscrow.sol";

contract MockENS {
    mapping(bytes32 => address) public owner;

    function setOwner(bytes32 node, address o) external {
        owner[node] = o;
    }

    function setSubnodeRecord(bytes32 node, bytes32 label, address o, address, uint64) external {
        require(owner[node] == msg.sender, "ens auth");
        owner[keccak256(abi.encodePacked(node, label))] = o;
    }
}

contract PaycallTest is Test, Deployer {
    using StateLibrary for IPoolManager;
    using PoolIdLibrary for PoolKey;

    D d;
    MockENS ens;
    PoolSwapTest router;
    bytes32 parentNode = keccak256("paycall.eth");

    address orch = makeAddr("orch");
    address creator = makeAddr("creator");
    address alice = makeAddr("alice"); // agent 1 owner
    address bob = makeAddr("bob"); // agent 2 owner
    address aliceW = makeAddr("aliceW");
    address bobW = makeAddr("bobW");
    address aliceRt = makeAddr("aliceRt");
    address bobRt = makeAddr("bobRt");
    address trader = makeAddr("trader");

    function setUp() public {
        ens = new MockENS();
        d = _deployCore(new PoolManager(address(this)), address(ens), parentNode, "PLAT", address(this), orch, address(this));
        ens.setOwner(parentNode, address(d.registry));
        _finish(d);
        router = new PoolSwapTest(d.pm);

        vm.prank(alice);
        d.registry.registerAgent("researcher", "RSCH", aliceW, aliceRt, "http://localhost:9001", "research");
        vm.prank(bob);
        d.registry.registerAgent("writer", "WRTR", bobW, bobRt, "http://localhost:9003", "writing");

        d.usdc.mint(creator, 10_000e6);
        vm.prank(creator);
        d.usdc.approve(address(d.escrow), type(uint256).max);
        d.usdc.mint(trader, 10_000e6);
        d.usdc.mint(alice, 10_000e6);
        for (uint256 i; i < 2; i++) {
            address w = i == 0 ? trader : alice;
            vm.startPrank(w);
            d.usdc.approve(address(router), type(uint256).max);
            IERC20(_token(1)).approve(address(router), type(uint256).max);
            vm.stopPrank();
        }
    }

    // ---------------- helpers ----------------

    function _token(uint256 id) internal view returns (address) {
        return d.registry.agent(id).token;
    }

    function _key(uint256 id) internal view returns (PoolKey memory) {
        return d.factory.keyFor(_token(id));
    }

    /// exact-in USDC -> agent token
    function _buy(address who, uint256 id, uint256 usdcIn) internal returns (uint256 out) {
        PoolKey memory k = _key(id);
        bool usdcIs0 = address(d.usdc) < _token(id);
        vm.prank(who, who);
        BalanceDelta delta = router.swap(
            k,
            SwapParams(usdcIs0, -int256(usdcIn), usdcIs0 ? TickMath.MIN_SQRT_PRICE + 1 : TickMath.MAX_SQRT_PRICE - 1),
            PoolSwapTest.TestSettings(false, false),
            ""
        );
        out = uint256(uint128(usdcIs0 ? delta.amount1() : delta.amount0()));
    }

    function _twoAgents() internal pure returns (uint256[] memory a) {
        a = new uint256[](2);
        a[0] = 1;
        a[1] = 2;
    }

    function _toSplitProposed(uint16 s0) internal returns (uint256 id) {
        vm.prank(creator);
        id = d.escrow.createTask(1000e6, keccak256("spec"), _twoAgents());
        vm.prank(orch);
        d.escrow.setPlan(id, keccak256("plan"));
        vm.prank(aliceRt);
        d.escrow.submitStage(id, 0, keccak256("r0"));
        vm.prank(bobW);
        d.escrow.submitStage(id, 1, keccak256("r1"));
        uint8[] memory scores = new uint8[](2);
        scores[0] = 90;
        scores[1] = 70;
        uint16[] memory split = new uint16[](2);
        split[0] = s0;
        split[1] = 10_000 - s0;
        vm.prank(orch);
        d.escrow.proposeSplit(id, scores, split);
    }

    // ---------------- hook ----------------

    function test_InsiderLock() public {
        _buy(alice, 1, 10e6); // no pending task: ok
        vm.prank(creator);
        uint256 id = d.escrow.createTask(1000e6, keccak256("spec"), _twoAgents());
        vm.prank(orch);
        d.escrow.setPlan(id, keccak256("plan"));
        assertEq(d.escrow.pending(1), 1);

        PoolKey memory k = _key(1);
        bool usdcIs0 = address(d.usdc) < _token(1);
        vm.prank(alice, alice);
        vm.expectRevert(); // InsiderLocked wrapped by PoolManager
        router.swap(
            k,
            SwapParams(usdcIs0, -int256(10e6), usdcIs0 ? TickMath.MIN_SQRT_PRICE + 1 : TickMath.MAX_SQRT_PRICE - 1),
            PoolSwapTest.TestSettings(false, false),
            ""
        );
        _buy(trader, 1, 10e6); // outsiders still trade
    }

    function test_DynamicFeeFromReputation() public {
        assertEq(d.hook.feeFor(1), 5250); // rep 50
        uint256 snap = vm.snapshotState();
        uint256 outRep50 = _buy(trader, 1, 100e6);
        vm.revertToState(snap);
        d.registry.setReputation(1, 100);
        assertEq(d.hook.feeFor(1), 500);
        uint256 outRep100 = _buy(trader, 1, 100e6);
        assertGt(outRep100, outRep50);
        assertEq(d.hook.feeFor(0), 3000); // PLAT pool
    }

    function test_ProtocolCutToRewardPool() public {
        PoolKey memory k = _key(1);
        bool usdcIs0 = address(d.usdc) < _token(1);
        _buy(trader, 1, 100e6); // PM now holds USDC
        uint256 before = d.usdc.balanceOf(address(d.staking));
        // exact-out buy: unspecified side = USDC -> cut
        vm.prank(trader, trader);
        router.swap(
            k,
            SwapParams(usdcIs0, int256(1000 ether), usdcIs0 ? TickMath.MIN_SQRT_PRICE + 1 : TickMath.MAX_SQRT_PRICE - 1),
            PoolSwapTest.TestSettings(false, false),
            ""
        );
        assertGt(d.usdc.balanceOf(address(d.staking)), before);
        (uint32 ts,,) = d.hook.obs(k.toId());
        assertEq(ts, block.timestamp); // price observation recorded
    }

    function test_POLRemovalBlocked() public {
        PoolKey memory k = _key(1);
        vm.prank(address(d.pm));
        vm.expectRevert(AgentHook.POLLocked.selector);
        d.hook.beforeRemoveLiquidity(address(d.escrow), k, ModifyLiquidityParams(0, 60, -1, 0), "");
        vm.prank(address(d.pm));
        vm.expectRevert(AgentHook.POLLocked.selector);
        d.hook.beforeRemoveLiquidity(address(d.factory), k, ModifyLiquidityParams(0, 60, -1, 0), "");
        vm.prank(address(d.pm));
        d.hook.beforeRemoveLiquidity(trader, k, ModifyLiquidityParams(0, 60, -1, 0), ""); // others ok
    }

    // ---------------- escrow ----------------

    function test_HappyPathSettlement() public {
        uint256 id = _toSplitProposed(6000);
        uint256 platBefore = d.plat.balanceOf(address(this));

        vm.prank(creator);
        d.escrow.approve(id);
        vm.prank(alice);
        d.escrow.approve(id);
        vm.recordLogs();
        vm.prank(bob, bob); // insider tx.origin must not block settlement swaps
        d.escrow.approve(id);

        TaskEscrow.Task memory t = d.escrow.getTask(id);
        assertEq(uint8(t.state), uint8(TaskEscrow.State.Settled));
        assertEq(d.usdc.balanceOf(aliceW), 450e6); // 600 * 75%
        assertEq(d.usdc.balanceOf(bobW), 300e6); // 400 * 75%
        assertEq(d.usdc.balanceOf(address(d.escrow)), 0);
        assertGe(d.usdc.balanceOf(address(d.staking)), 50e6); // 5% reward pool
        assertGt(d.plat.balanceOf(address(this)), platBefore); // PLAT buyback -> treasury
        assertEq(IERC20(_token(1)).balanceOf(address(d.escrow)), 0); // all bought tokens locked as POL
        assertEq(d.escrow.pending(1), 0);
        assertEq(d.registry.reputation(1), 70); // (50+90)/2

        // Buyback events emitted with taskId; POL tagged
        Vm.Log[] memory logs = vm.getRecordedLogs();
        uint256 buybacks;
        uint256 pols;
        for (uint256 i; i < logs.length; i++) {
            if (logs[i].topics[0] == AgentHook.Buyback.selector) buybacks++;
            if (logs[i].topics[0] == AgentHook.POLAdded.selector) pols++;
        }
        assertEq(buybacks, 3); // 2 agents + PLAT
        assertEq(pols, 2);
        assertEq(d.registry.text(d.registry.taskNode(id), "status"), "settled");

        // after settlement the insider can trade again
        _buy(alice, 1, 1e6);
    }

    function test_ApprovalWindowExpiryApproves() public {
        uint256 id = _toSplitProposed(5000);
        vm.expectRevert(bytes("window"));
        d.escrow.finalize(id);
        vm.warp(block.timestamp + 1 days + 1);
        d.escrow.finalize(id);
        assertEq(uint8(d.escrow.getTask(id).state), uint8(TaskEscrow.State.Settled));
    }

    function test_DisputeMedianAndSlash() public {
        address[3] memory rs = [makeAddr("r1"), makeAddr("r2"), makeAddr("r3")];
        for (uint256 i; i < 3; i++) {
            d.plat.mint(rs[i], 100 ether);
            vm.startPrank(rs[i]);
            d.plat.approve(address(d.staking), 100 ether);
            d.staking.stake();
            vm.stopPrank();
        }
        uint256 id = _toSplitProposed(8000);
        vm.prank(bob);
        d.escrow.dispute(id);
        assertEq(uint8(d.escrow.getTask(id).state), uint8(TaskEscrow.State.Disputed));

        address[] memory assigned = d.staking.getDispute(id).resolvers;
        uint16[] memory s = new uint16[](2);
        s[0] = 4000;
        s[1] = 6000;
        vm.prank(assigned[0]);
        d.staking.submitRuling(id, s);
        s[0] = 6000;
        s[1] = 4000;
        vm.prank(assigned[1]);
        d.staking.submitRuling(id, s);
        // assigned[2] offline

        vm.expectRevert(bytes("pending"));
        d.staking.resolve(id);
        vm.warp(block.timestamp + 1 days + 1);
        d.staking.resolve(id);

        TaskEscrow.Task memory t = d.escrow.getTask(id);
        assertEq(uint8(t.state), uint8(TaskEscrow.State.Resolved));
        assertEq(t.split[0], 5000); // median of 2 = mean
        assertEq(t.split[1], 5000);
        assertEq(d.usdc.balanceOf(aliceW), 375e6);
        assertEq(d.staking.stakeOf(assigned[2]), 50 ether); // slashed 50%
        assertEq(d.staking.stakerCount(), 2); // below min -> inactive
        assertEq(d.plat.balanceOf(assigned[0]), 25 ether);
        assertEq(d.plat.balanceOf(assigned[1]), 25 ether);

        // slashed resolver tops up 50 -> active again
        d.plat.mint(assigned[2], 50 ether);
        vm.startPrank(assigned[2]);
        d.plat.approve(address(d.staking), 50 ether);
        d.staking.stake();
        vm.stopPrank();
        assertEq(d.staking.stakeOf(assigned[2]), 100 ether);
        assertEq(d.staking.stakerCount(), 3);
    }

    // ---------------- registry / ENS ----------------

    function test_ENSRecordPermissions() public {
        bytes32 node = d.registry.agent(1).node;
        assertEq(d.registry.addr(node), aliceW);
        assertEq(ens.owner(node), address(d.registry));
        vm.prank(aliceRt);
        d.registry.setText(node, "a2a", "http://new");
        assertEq(d.registry.text(node, "a2a"), "http://new");
        vm.prank(aliceRt);
        vm.expectRevert(AgentRegistry.Unauthorized.selector);
        d.registry.setText(node, "reputation", "100");
        vm.prank(bobRt);
        vm.expectRevert(AgentRegistry.Unauthorized.selector);
        d.registry.setText(node, "a2a", "http://evil");
    }
}
