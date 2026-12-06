// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Base} from "./Base.t.sol";
import {HToken} from "../src/HToken.sol";
import {PriceOracle} from "../src/PriceOracle.sol";
import {HerdrVenue} from "../src/HerdrVenue.sol";
import {Faucet} from "../src/Faucet.sol";

contract PrimitivesTest is Base {
    address alice = makeAddr("alice");

    function test_TokenMintBurnOnlyMinter() public {
        vm.expectRevert(HToken.NotMinter.selector);
        vm.prank(alice);
        usdc.mint(alice, 1);
        vm.startPrank(address(venue));
        usdc.mint(alice, 5);
        usdc.burnFrom(alice, 2);
        vm.stopPrank();
        assertEq(usdc.balanceOf(alice), 3);
        assertEq(usdc.decimals(), 6);
    }

    function test_OracleJumpLimit() public {
        (address[] memory a, uint256[] memory p) = _one(address(btc), 55_000e8);
        oracle.setPrices(a, p);
        (a, p) = _one(address(btc), 60_600e8);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.PriceJump.selector, address(btc), 55_000e8, 60_600e8));
        oracle.setPrices(a, p);
        oracle.forcePrices(a, p);
        (uint256 px,) = oracle.price(address(btc));
        assertEq(px, 60_600e8);
    }

    function test_OracleOnlyPosterAndOwner() public {
        (address[] memory a, uint256[] memory p) = _one(address(btc), 50_000e8);
        vm.startPrank(alice);
        vm.expectRevert(PriceOracle.NotPoster.selector);
        oracle.setPrices(a, p);
        vm.expectRevert();
        oracle.forcePrices(a, p);
        vm.stopPrank();
    }

    function test_OracleStaleAndUsd() public {
        assertEq(oracle.freshPrice(address(btc)), 50_000e8);
        vm.warp(block.timestamp + 1801);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.StalePrice.selector, address(btc)));
        oracle.freshPrice(address(btc));
        assertEq(oracle.freshPrice(address(usdc)), 1e8);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.StalePrice.selector, alice));
        oracle.freshPrice(alice);
    }

    function test_VenueMath6To18And18To6() public view {
        assertEq(venue.quote(address(usdc), address(nvda), 1000e6), 9.99e18);
        assertEq(venue.quote(address(btc), address(usdc), 1e18), 49_950e6);
        assertEq(venue.quote(address(btc), address(nvda), 1e18), 499.5e18);
    }

    function test_VenueSwapBurnsAndMints() public {
        vm.prank(address(faucet));
        usdc.mint(alice, 1000e6);
        vm.startPrank(alice);
        vm.expectRevert(abi.encodeWithSelector(HerdrVenue.Slippage.selector, 9.99e18, 10e18));
        venue.swap(address(usdc), address(nvda), 1000e6, 10e18);
        uint256 out = venue.swap(address(usdc), address(nvda), 1000e6, 9.99e18);
        vm.stopPrank();
        assertEq(out, 9.99e18);
        assertEq(usdc.balanceOf(alice), 0);
        assertEq(nvda.balanceOf(alice), 9.99e18);
    }

    function test_VenueRejectsStale() public {
        vm.warp(block.timestamp + 1801);
        vm.expectRevert(abi.encodeWithSelector(PriceOracle.StalePrice.selector, address(nvda)));
        venue.quote(address(usdc), address(nvda), 1e6);
    }

    function test_FaucetCooldown() public {
        assertEq(faucet.nextDripAt(alice), 0);
        vm.startPrank(alice);
        faucet.drip();
        vm.expectRevert(abi.encodeWithSelector(Faucet.TooSoon.selector, block.timestamp + 1 days));
        faucet.drip();
        vm.warp(block.timestamp + 1 days);
        faucet.drip();
        vm.stopPrank();
        assertEq(usdc.balanceOf(alice), 20_000e6);
    }
}
