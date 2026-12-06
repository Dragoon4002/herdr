// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Base} from "./Base.t.sol";
import {IERC20Errors} from "@openzeppelin/contracts/interfaces/draft-IERC6093.sol";
import {HToken} from "../src/HToken.sol";
import {PriceOracle} from "../src/PriceOracle.sol";
import {FundVault} from "../src/FundVault.sol";
import {FundFactory} from "../src/FundFactory.sol";

contract FundVaultTest is Base {
    FundFactory factory;
    FundVault vault;
    address manager = makeAddr("manager");
    address executor = makeAddr("executor");
    address alice = makeAddr("alice");
    address bob = makeAddr("bob");
    address carol = makeAddr("carol");

    function setUp() public override {
        super.setUp();
        factory = new FundFactory(venue, address(usdc));
        vault = _createFund(1_000_000e6);
    }

    function _createFund(uint256 cap) internal returns (FundVault) {
        address[] memory allowed = new address[](2);
        (allowed[0], allowed[1]) = (address(btc), address(nvda));
        vm.prank(manager);
        return FundVault(factory.createFund("Herdr Alpha", "hALPHA", executor, allowed, cap, 2000, "uaid:x", "0.0.1"));
    }

    function _invite(address who) internal {
        vm.prank(manager);
        vault.setInvestor(who, true);
    }

    function _deposit(address who, uint256 amount) internal {
        if (!vault.isInvestor(who)) _invite(who);
        vm.prank(address(faucet));
        usdc.mint(who, amount);
        vm.startPrank(who);
        usdc.approve(address(vault), amount);
        vault.requestDeposit(amount);
        vm.stopPrank();
    }

    function _trade(address tokenIn, address tokenOut, uint256 amountIn) internal returns (uint256) {
        vm.prank(executor);
        return vault.trade(tokenIn, tokenOut, amountIn, 0, keccak256("d"));
    }

    function _redeemAll(address who) internal {
        uint256 shares = vault.balanceOf(who);
        vm.prank(who);
        vault.requestRedeem(shares);
    }

    function test_FactoryRegistry() public view {
        address[] memory list = factory.funds();
        assertEq(list.length, 1);
        assertEq(list[0], address(vault));
        assertEq(vault.manager(), manager);
        assertEq(vault.executor(), executor);
        assertEq(vault.asset(), address(usdc));
        assertEq(vault.allowedAssets().length, 3);
        assertEq(vault.maxTradeBps(), 2000);
        assertEq(vault.sharePriceUsd(), 1e8);
    }

    function test_HappyPathFaucetDepositSettleTradeRedeem() public {
        _invite(alice);
        vm.startPrank(alice);
        faucet.drip();
        usdc.approve(address(vault), 10_000e6);
        vault.requestDeposit(10_000e6);
        vm.stopPrank();
        assertEq(vault.navUsd(), 0);
        (uint256 dep,, uint256 n) = vault.pendingTotals();
        assertEq(dep, 10_000e6);
        assertEq(n, 1);

        vault.settle();
        assertEq(vault.balanceOf(alice), 10_000e18);
        assertEq(vault.sharePriceUsd(), 1e8);

        assertEq(_trade(address(usdc), address(nvda), 2000e6), 19.98e18);
        assertEq(nvda.balanceOf(address(vault)), 19.98e18);
        assertEq(nvda.balanceOf(executor), 0);

        _redeemAll(alice);
        assertEq(vault.balanceOf(address(vault)), 10_000e18);
        vault.settle();
        assertEq(vault.totalSupply(), 0);
        assertEq(nvda.balanceOf(address(vault)), 0);
        assertEq(usdc.balanceOf(alice), 8000e6 + 1996.002e6);
    }

    function test_RedeemSellsProRataWhenCashShort() public {
        _deposit(alice, 10_000e6);
        _deposit(bob, 10_000e6);
        vault.settle();
        _trade(address(usdc), address(nvda), 4000e6);
        _trade(address(usdc), address(btc), 3990e6);
        _trade(address(usdc), address(nvda), 3980e6);
        uint256 navBefore = vault.navUsd();
        uint256 nvdaBefore = nvda.balanceOf(address(vault));
        uint256 btcBefore = btc.balanceOf(address(vault));

        _redeemAll(alice);
        vault.settle();

        uint256 owed = navBefore / 2 / 100;
        assertApproxEqAbs(usdc.balanceOf(alice), owed, 1);
        assertLt(nvda.balanceOf(address(vault)), nvdaBefore);
        assertLt(btc.balanceOf(address(vault)), btcBefore);
        assertApproxEqRel(nvda.balanceOf(address(vault)) * btcBefore, btc.balanceOf(address(vault)) * nvdaBefore, 1e12);
        assertApproxEqRel(vault.navUsd(), navBefore / 2, 0.001e18);
        assertEq(vault.totalSupply(), vault.balanceOf(bob));
    }

    function test_DepositsAtNavAfterGain() public {
        _deposit(alice, 10_000e6);
        vault.settle();
        _trade(address(usdc), address(nvda), 2000e6);
        _setPrices(50_000e8, 110e8);
        _deposit(bob, 1000e6);
        uint256 px = vault.sharePriceUsd();
        vault.settle();
        assertGt(px, 1e8);
        assertApproxEqRel(vault.balanceOf(bob), 1000e8 * 1e18 / px, 1e9);
    }

    function test_CancelDeposit() public {
        _deposit(alice, 500e6);
        vm.prank(alice);
        vault.cancelDeposit();
        assertEq(usdc.balanceOf(alice), 500e6);
        vault.settle();
        assertEq(vault.totalSupply(), 0);
    }

    function test_ExecutorAndManagerCannotExtract() public {
        _deposit(alice, 10_000e6);
        vault.settle();
        HToken rogue = new HToken("Rogue", "RG", 18);
        rogue.setMinter(address(venue), true);
        oracle.forcePrices(_arr(address(rogue)), _arr(1e8));

        vm.startPrank(executor);
        vm.expectRevert(FundVault.AssetNotAllowed.selector);
        vault.trade(address(usdc), address(rogue), 100e6, 0, 0);
        vm.expectRevert(FundVault.NotManager.selector);
        vault.setExecutor(executor);
        vm.stopPrank();

        vm.startPrank(manager);
        vm.expectRevert(FundVault.NotExecutor.selector);
        vault.trade(address(usdc), address(nvda), 100e6, 0, 0);
        vm.expectRevert(abi.encodeWithSelector(IERC20Errors.ERC20InsufficientBalance.selector, manager, 0, 1));
        vault.emergencyExit(1);
        vm.stopPrank();

        _assertNoSweepSelectors();
        assertEq(usdc.balanceOf(address(vault)), 10_000e6);
        assertEq(usdc.balanceOf(executor) + usdc.balanceOf(manager), 0);
    }

    function _assertNoSweepSelectors() internal {
        string[6] memory sigs = [
            "withdraw(uint256)",
            "sweep(address)",
            "rescue(address,uint256)",
            "transferAsset(address,address,uint256)",
            "execute(address,bytes)",
            "redeem(uint256,address,address)"
        ];
        for (uint256 i; i < sigs.length; ++i) {
            vm.prank(manager);
            (bool ok,) = address(vault).call(abi.encodeWithSignature(sigs[i], address(usdc), 1, manager));
            assertFalse(ok);
        }
    }

    function test_EmergencyExitInKindWhilePausedAndStale() public {
        _deposit(alice, 10_000e6);
        _deposit(bob, 10_000e6);
        vault.settle();
        _trade(address(usdc), address(nvda), 4000e6);
        _deposit(carol, 3000e6);
        vm.prank(manager);
        vault.setPaused(true);
        vm.warp(block.timestamp + 1 days);

        vm.expectRevert(FundVault.IsPaused.selector);
        _trade(address(usdc), address(nvda), 1e6);

        uint256 shares = vault.balanceOf(alice);
        vm.prank(alice);
        vault.emergencyExit(shares);
        assertEq(usdc.balanceOf(alice), 8000e6);
        assertEq(nvda.balanceOf(alice), 19.98e18);
        assertEq(usdc.balanceOf(address(vault)), 8000e6 + 3000e6);
        (uint256 dep,,) = vault.pendingTotals();
        assertEq(dep, 3000e6);
    }

    function test_StalePriceBlocksTradeAndSettle() public {
        _deposit(alice, 10_000e6);
        vault.settle();
        vm.warp(block.timestamp + 1801);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.StalePrice.selector, address(btc)));
        _trade(address(usdc), address(nvda), 100e6);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.StalePrice.selector, address(btc)));
        vault.settle();
    }

    function test_PerTradeCap() public {
        _deposit(alice, 10_000e6);
        vault.settle();
        vm.expectRevert(abi.encodeWithSelector(FundVault.TradeTooLarge.selector, 2001e8, 2000e8));
        _trade(address(usdc), address(nvda), 2001e6);
        _trade(address(usdc), address(nvda), 2000e6);
    }

    function test_TvlCap() public {
        vault = _createFund(15_000e6);
        _deposit(alice, 10_000e6);
        _invite(bob);
        vm.prank(address(faucet));
        usdc.mint(bob, 6000e6);
        vm.startPrank(bob);
        usdc.approve(address(vault), 6000e6);
        vm.expectRevert(FundVault.TvlCapExceeded.selector);
        vault.requestDeposit(6000e6);
        vault.requestDeposit(5000e6);
        vm.stopPrank();
    }

    function test_FirstDepositInflationAttackFails() public {
        _deposit(alice, 1e6);
        vault.settle();
        vm.prank(alice);
        vault.requestRedeem(1e18 - 1);
        vault.settle();
        vm.prank(address(faucet));
        usdc.mint(address(vault), 10_000e6);

        _deposit(bob, 1000e6);
        vault.settle();
        uint256 bobUsd = vault.balanceOf(bob) * vault.sharePriceUsd() / 1e18;
        assertGe(bobUsd, 1000e8);
    }

    function test_DepositRequiresInvite() public {
        assertTrue(vault.isInvestor(manager));
        vm.prank(address(faucet));
        usdc.mint(alice, 100e6);
        vm.startPrank(alice);
        usdc.approve(address(vault), 100e6);
        vm.expectRevert(FundVault.NotInvestor.selector);
        vault.requestDeposit(100e6);
        vm.stopPrank();

        vm.expectEmit(address(vault));
        emit FundVault.InvestorSet(alice, true);
        _invite(alice);
        vm.prank(alice);
        vault.requestDeposit(100e6);
        (uint256 dep,) = vault.pendingOf(alice);
        assertEq(dep, 100e6);
    }

    function test_OnlyManagerSetsInvestors() public {
        vm.prank(executor);
        vm.expectRevert(FundVault.NotManager.selector);
        vault.setInvestor(alice, true);
        vm.prank(alice);
        vm.expectRevert(FundVault.NotManager.selector);
        vault.setInvestor(alice, true);
        vm.prank(manager);
        vm.expectRevert(FundVault.InvalidConfig.selector);
        vault.setInvestor(address(0), true);
    }

    function test_InvestorListAddRemove() public {
        _invite(alice);
        _invite(bob);
        _invite(carol);
        _invite(bob);
        assertEq(vault.investors().length, 4);
        vm.prank(manager);
        vault.setInvestor(alice, false);
        address[] memory list = vault.investors();
        assertEq(list.length, 3);
        assertFalse(vault.isInvestor(alice));
        assertTrue(vault.isInvestor(carol));
        for (uint256 i; i < list.length; ++i) {
            assertTrue(list[i] != alice);
        }
        _invite(alice);
        assertEq(vault.investors().length, 4);
    }

    function test_RemovedInvestorCanStillLeave() public {
        _deposit(alice, 10_000e6);
        _deposit(bob, 10_000e6);
        _deposit(alice, 500e6);
        vault.settle();
        _deposit(alice, 200e6);
        vm.startPrank(manager);
        vault.setInvestor(alice, false);
        vault.setInvestor(bob, false);
        vm.stopPrank();

        vm.startPrank(alice);
        vm.expectRevert(FundVault.NotInvestor.selector);
        vault.requestDeposit(1e6);
        vault.cancelDeposit();
        vault.requestRedeem(vault.balanceOf(alice));
        vm.stopPrank();
        vault.settle();
        assertEq(vault.balanceOf(alice), 0);
        assertEq(usdc.balanceOf(alice), 10_700e6);

        uint256 bobShares = vault.balanceOf(bob);
        vm.prank(bob);
        vault.emergencyExit(bobShares);
        assertEq(usdc.balanceOf(bob), 10_000e6);
    }

    function _arr(address a) internal pure returns (address[] memory r) {
        r = new address[](1);
        r[0] = a;
    }

    function _arr(uint256 v) internal pure returns (uint256[] memory r) {
        r = new uint256[](1);
        r[0] = v;
    }
}
