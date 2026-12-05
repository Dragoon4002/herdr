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
import {AgentRegistry, EnsV2, Grant} from "../src/AgentRegistry.sol";
import {TaskEscrow} from "../src/TaskEscrow.sol";
import {Billing} from "../src/Billing.sol";

/// ENSv2 stand-ins: factory deploys a fresh mock per proxy (impl 1 = registry, else resolver)
contract MockV2Factory {
    function deployProxy(address impl, uint256, bytes calldata data) external returns (address p) {
        p = impl == address(1) ? address(new MockUserRegistry()) : address(new MockResolver());
        (bool ok,) = p.call(data);
        require(ok, "init");
    }
}

contract MockUserRegistry {
    address admin;
    mapping(string => address) public getResolver;

    function initialize(Grant[] calldata g) external {
        admin = g[0].account;
    }

    function register(string calldata label, address, address, address resolver, uint256, uint64) external {
        require(msg.sender == admin && getResolver[label] == address(0), "register");
        getResolver[label] = resolver;
    }

    function setParent(address, string calldata) external {}
}

contract MockResolver {
    address admin;
    mapping(bytes32 => mapping(address => bool)) setter; // key -> account
    mapping(bytes32 => mapping(string => string)) texts; // keccak(dns name)
    mapping(bytes32 => address) addrs;

    function initialize(Grant[] calldata g, bytes[] calldata) external {
        admin = g[0].account;
    }

    function grantSetterRoles(bytes calldata s, address a) external {
        require(msg.sender == admin, "grant");
        (, string memory key,) = abi.decode(s[4:], (bytes, string, string));
        setter[keccak256(bytes(key))][a] = true;
    }

    function setText(bytes calldata name, string calldata key, string calldata value) external {
        require(msg.sender == admin || setter[keccak256(bytes(key))][msg.sender], "EACUnauthorizedAccountRoles");
        texts[keccak256(name)][key] = value;
    }

    function setAddress(bytes calldata name, uint256, bytes calldata a) external {
        require(msg.sender == admin, "addr");
        addrs[keccak256(name)] = address(bytes20(a));
    }

    function text(bytes calldata name, string calldata key) external view returns (string memory) {
        return texts[keccak256(name)][key];
    }

    function addr(bytes calldata name) external view returns (address) {
        return addrs[keccak256(name)];
    }
}

contract PaycallTest is Test, Deployer {
    using StateLibrary for IPoolManager;
    using PoolIdLibrary for PoolKey;

    D d;
    PoolSwapTest router;

    address orch = makeAddr("orch");
    address creator = makeAddr("creator");
    address alice = makeAddr("alice"); // agent 1 owner
    address bob = makeAddr("bob"); // agent 2 owner
    address aliceW = makeAddr("aliceW");
    address bobW = makeAddr("bobW");
    address aliceRt = makeAddr("aliceRt");
    address bobRt = makeAddr("bobRt");
    address trader = makeAddr("trader");
    address biller = makeAddr("biller");

    function setUp() public {
        EnsV2 memory ens = EnsV2(address(new MockV2Factory()), address(1), address(2), address(3));
        d = _deployCore(new PoolManager(address(this)), ens, "paycall", "PLAT", address(this), orch, biller, address(this), 1 days, 1 days);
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

    function _token(uint256 id) internal view returns (address) {
        return d.registry.agent(id).token;
    }

    function _key(uint256 id) internal view returns (PoolKey memory) {
        return d.factory.keyFor(_token(id));
    }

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

        Vm.Log[] memory logs = vm.getRecordedLogs();
        uint256 buybacks;
        uint256 pols;
        for (uint256 i; i < logs.length; i++) {
            if (logs[i].topics[0] == AgentHook.Buyback.selector) buybacks++;
            if (logs[i].topics[0] == AgentHook.POLAdded.selector) pols++;
        }
        assertEq(buybacks, 3); // 2 agents + PLAT
        assertEq(pols, 2);
        assertEq(_text(d.registry.taskNode(id), "status"), "settled");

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

    function _text(bytes32 node, string memory key) internal view returns (string memory) {
        return MockResolver(d.registry.resolverOf(node)).text(d.registry.dnsOf(node), key);
    }

    function test_ENSRecordPermissions() public {
        bytes32 node = d.registry.agent(1).node;
        MockResolver res = MockResolver(d.registry.resolverOf(node));
        bytes memory dns = d.registry.dnsOf(node);
        assertEq(dns, bytes.concat(hex"0a", "researcher", hex"06", "agents", hex"07", "paycall", hex"03", "eth", hex"00"));
        assertEq(res.addr(dns), aliceW);
        assertTrue(res != MockResolver(d.registry.resolverOf(d.registry.agent(2).node))); // per-agent resolver
        vm.prank(aliceRt);
        res.setText(dns, "a2a", "http://new");
        assertEq(res.text(dns, "a2a"), "http://new");
        vm.prank(aliceRt);
        res.setText(dns, "connectors", "github,notion");
        assertEq(res.text(dns, "connectors"), "github,notion");
        vm.prank(aliceRt);
        vm.expectRevert(bytes("EACUnauthorizedAccountRoles"));
        res.setText(dns, "reputation", "100");
        vm.prank(bobRt);
        vm.expectRevert(bytes("EACUnauthorizedAccountRoles"));
        res.setText(dns, "a2a", "http://evil");
        vm.prank(aliceRt);
        vm.expectRevert(AgentRegistry.Unauthorized.selector);
        d.registry.setText(node, "a2a", "http://x");
    }

    address hirer = makeAddr("hirer");

    function _open(uint32 maxHours) internal returns (uint256 id) {
        vm.prank(alice);
        d.registry.setPrice(1, 2e6);
        d.usdc.mint(hirer, 100e6);
        vm.startPrank(hirer);
        d.usdc.approve(address(d.billing), type(uint256).max);
        id = d.billing.open(1, maxHours);
        vm.stopPrank();
    }

    function _charge(uint256 id) internal returns (uint256) {
        vm.prank(biller);
        return d.billing.charge(id);
    }

    function test_HostedAgentPriceAndRecords() public {
        address carol = makeAddr("carol");
        address carolRt = makeAddr("carolRt");
        vm.prank(carol);
        uint256 id = d.registry.registerHostedAgent("analyst", "ANLS", makeAddr("carolW"), carolRt, "http://a", "analysis", 3e6);
        assertEq(d.registry.pricePerHour(id), 3e6);
        bytes32 node = d.registry.agent(id).node;
        assertEq(_text(node, "price.hour"), "3000000");

        vm.prank(carolRt);
        vm.expectRevert(AgentRegistry.Unauthorized.selector);
        d.registry.setPrice(id, 1);
        vm.prank(carol);
        d.registry.setPrice(id, 4e6);
        assertEq(_text(node, "price.hour"), "4000000");

        MockResolver res = MockResolver(d.registry.resolverOf(node));
        bytes memory dns = d.registry.dnsOf(node);
        vm.prank(carolRt);
        res.setText(dns, "image", "paycall/analyst:dev");
        vm.prank(carol);
        res.setText(dns, "env.hirer", "NOTION_TOKEN");
        assertEq(res.text(dns, "image"), "paycall/analyst:dev");
        assertEq(res.text(dns, "env.hirer"), "NOTION_TOKEN");
        vm.prank(carolRt);
        vm.expectRevert(bytes("EACUnauthorizedAccountRoles"));
        res.setText(dns, "price.hour", "1"); // onchain price is the source of truth
    }

    function test_BillingOpenEscrows() public {
        uint256 id = _open(3);
        assertEq(d.usdc.balanceOf(address(d.billing)), 6e6);
        assertEq(d.usdc.balanceOf(hirer), 94e6);
        Billing.Session memory s = d.billing.getSession(id);
        assertEq(s.hirer, hirer);
        assertEq(s.price, 2e6);
        assertEq(s.escrowed, 6e6);

        vm.prank(hirer);
        vm.expectRevert(bytes("args"));
        d.billing.open(2, 1); // agent 2 has no price
    }

    function test_BillingChargeOnlyBiller() public {
        uint256 id = _open(3);
        vm.warp(block.timestamp + 1);
        vm.prank(hirer);
        vm.expectRevert(Billing.Unauthorized.selector);
        d.billing.charge(id);
    }

    function test_BillingChargeCapsAtElapsedAndEscrow() public {
        uint256 id = _open(3);
        assertEq(_charge(id), 0); // 0s elapsed
        vm.warp(block.timestamp + 1);
        assertEq(_charge(id), 2e6); // hour 1 billed on start
        vm.warp(block.timestamp + 30 minutes);
        assertEq(_charge(id), 0); // same hour
        vm.warp(block.timestamp + 1 hours);
        assertEq(_charge(id), 2e6); // hour 2
        vm.warp(block.timestamp + 10 hours);
        assertEq(_charge(id), 2e6); // capped at escrow
        assertEq(_charge(id), 0);
        assertEq(d.billing.getSession(id).charged, 6e6);
    }

    function test_BillingSplitAndBuyback() public {
        uint256 id = _open(3);
        vm.warp(block.timestamp + 2 hours);
        uint256 treasury = d.usdc.balanceOf(address(this));
        vm.recordLogs();
        assertEq(_charge(id), 4e6);
        assertEq(d.usdc.balanceOf(aliceW), 3.2e6); // 80%
        assertEq(d.usdc.balanceOf(address(this)) - treasury, 0.2e6); // 5%
        assertEq(d.usdc.balanceOf(address(d.billing)), 2e6); // rest of escrow only
        assertEq(IERC20(_token(1)).balanceOf(address(d.billing)), 0); // bought tokens locked as POL

        Vm.Log[] memory logs = vm.getRecordedLogs();
        bool charged;
        bool buyback;
        bool pol;
        for (uint256 i; i < logs.length; i++) {
            bytes32 t = logs[i].topics[0];
            if (t == Billing.Charged.selector) {
                (uint256 amt, uint256 pay, uint256 buy, uint256 prot) = abi.decode(logs[i].data, (uint256, uint256, uint256, uint256));
                assertEq(amt, pay + buy + prot);
                assertEq(buy, 0.6e6); // 15%
                charged = true;
            }
            if (t == AgentHook.SessionBuyback.selector) {
                assertEq(uint256(logs[i].topics[1]), id);
                assertEq(uint256(logs[i].topics[2]), 1);
                buyback = true;
            }
            if (t == AgentHook.POLAdded.selector) {
                assertEq(address(uint160(uint256(logs[i].topics[2]))), address(d.billing));
                pol = true;
            }
            assertTrue(t != AgentHook.Buyback.selector); // task event stays task-only
        }
        assertTrue(charged && buyback && pol);

        PoolKey memory k = _key(1);
        vm.prank(address(d.pm));
        vm.expectRevert(AgentHook.POLLocked.selector);
        d.hook.beforeRemoveLiquidity(address(d.billing), k, ModifyLiquidityParams(0, 60, -1, 0), "");
    }

    function test_BillingCloseRefunds() public {
        uint256 id = _open(3);
        vm.warp(block.timestamp + 1);
        vm.prank(biller);
        d.billing.close(id);
        assertEq(d.usdc.balanceOf(hirer), 98e6); // 1 hour billed, 2 refunded
        assertEq(d.usdc.balanceOf(address(d.billing)), 0);
        assertTrue(d.billing.getSession(id).closed);
        vm.prank(biller);
        vm.expectRevert(Billing.Closed.selector);
        d.billing.charge(id);
    }

    function test_BillingHirerCloseOnlyAfterMaxHours() public {
        uint256 id = _open(3);
        vm.warp(block.timestamp + 3 hours - 1);
        vm.prank(hirer);
        vm.expectRevert(Billing.Unauthorized.selector);
        d.billing.close(id);
        vm.prank(trader);
        vm.expectRevert(Billing.Unauthorized.selector);
        d.billing.close(id);
        vm.warp(block.timestamp + 1);
        vm.prank(hirer);
        d.billing.close(id);
        assertEq(d.billing.getSession(id).charged, 6e6);
        assertEq(d.usdc.balanceOf(hirer), 94e6);
    }

    function test_BillingPriceFrozenAtOpen() public {
        uint256 id = _open(3);
        vm.prank(alice);
        d.registry.setPrice(1, 5e6);
        vm.warp(block.timestamp + 1);
        assertEq(_charge(id), 2e6);
        assertEq(d.billing.getSession(id).price, 2e6);
    }
}
