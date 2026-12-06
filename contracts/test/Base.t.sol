// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Test} from "forge-std/Test.sol";
import {HToken} from "../src/HToken.sol";
import {PriceOracle} from "../src/PriceOracle.sol";
import {HerdrVenue} from "../src/HerdrVenue.sol";
import {Faucet} from "../src/Faucet.sol";

abstract contract Base is Test {
    HToken usdc;
    HToken btc;
    HToken nvda;
    PriceOracle oracle;
    HerdrVenue venue;
    Faucet faucet;

    function setUp() public virtual {
        vm.warp(1_733_500_000);
        usdc = new HToken("Herdr USDC", "hUSDC", 6);
        btc = new HToken("Herdr BTC", "hBTC", 18);
        nvda = new HToken("Herdr NVDA", "hNVDA", 18);
        oracle = new PriceOracle(address(usdc), address(this));
        venue = new HerdrVenue(oracle);
        faucet = new Faucet(usdc);
        usdc.setMinter(address(venue), true);
        btc.setMinter(address(venue), true);
        nvda.setMinter(address(venue), true);
        usdc.setMinter(address(faucet), true);
        _setPrices(50_000e8, 100e8);
    }

    function _setPrices(uint256 btcPx, uint256 nvdaPx) internal {
        address[] memory a = new address[](2);
        uint256[] memory p = new uint256[](2);
        (a[0], a[1], p[0], p[1]) = (address(btc), address(nvda), btcPx, nvdaPx);
        oracle.forcePrices(a, p);
    }

    function _one(address asset, uint256 px) internal pure returns (address[] memory a, uint256[] memory p) {
        a = new address[](1);
        p = new uint256[](1);
        (a[0], p[0]) = (asset, px);
    }
}
