// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Math} from "@openzeppelin/contracts/utils/math/Math.sol";
import {IERC20Metadata} from "@openzeppelin/contracts/token/ERC20/extensions/IERC20Metadata.sol";
import {HToken} from "./HToken.sol";
import {PriceOracle} from "./PriceOracle.sol";

contract HerdrVenue {
    uint256 public constant feeBps = 10;
    uint256 private constant BPS = 10_000;

    PriceOracle public immutable oracle;

    error SameToken();
    error Slippage(uint256 amountOut, uint256 minOut);

    event Swapped(
        address indexed trader, address indexed tokenIn, address indexed tokenOut, uint256 amountIn, uint256 amountOut
    );

    constructor(PriceOracle oracle_) {
        oracle = oracle_;
    }

    function quote(address tokenIn, address tokenOut, uint256 amountIn) public view returns (uint256) {
        if (tokenIn == tokenOut) revert SameToken();
        uint256 num = 10 ** IERC20Metadata(tokenOut).decimals() * (BPS - feeBps);
        uint256 den = 10 ** IERC20Metadata(tokenIn).decimals() * oracle.freshPrice(tokenOut) * BPS;
        return Math.mulDiv(amountIn * oracle.freshPrice(tokenIn), num, den);
    }

    function swap(address tokenIn, address tokenOut, uint256 amountIn, uint256 minOut)
        external
        returns (uint256 amountOut)
    {
        amountOut = quote(tokenIn, tokenOut, amountIn);
        if (amountOut < minOut) revert Slippage(amountOut, minOut);
        HToken(tokenIn).burnFrom(msg.sender, amountIn);
        HToken(tokenOut).mint(msg.sender, amountOut);
        emit Swapped(msg.sender, tokenIn, tokenOut, amountIn, amountOut);
    }
}
