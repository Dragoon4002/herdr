// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {IHooks} from "@uniswap/v4-core/src/interfaces/IHooks.sol";
import {PoolKey} from "@uniswap/v4-core/src/types/PoolKey.sol";
import {PoolIdLibrary} from "@uniswap/v4-core/src/types/PoolId.sol";
import {Currency} from "@uniswap/v4-core/src/types/Currency.sol";
import {BalanceDelta} from "@uniswap/v4-core/src/types/BalanceDelta.sol";
import {ModifyLiquidityParams, SwapParams} from "@uniswap/v4-core/src/types/PoolOperation.sol";
import {LPFeeLibrary} from "@uniswap/v4-core/src/libraries/LPFeeLibrary.sol";
import {TickMath} from "@uniswap/v4-core/src/libraries/TickMath.sol";
import {StateLibrary} from "@uniswap/v4-core/src/libraries/StateLibrary.sol";
import {LiquidityAmounts} from "@uniswap/v4-periphery/src/libraries/LiquidityAmounts.sol";

library PoolLib {
    using StateLibrary for IPoolManager;
    using PoolIdLibrary for PoolKey;

    int24 internal constant SPACING = 60;

    function keyFor(address token, address usdc, address hook) internal pure returns (PoolKey memory) {
        (address c0, address c1) = token < usdc ? (token, usdc) : (usdc, token);
        return PoolKey(Currency.wrap(c0), Currency.wrap(c1), LPFeeLibrary.DYNAMIC_FEE_FLAG, SPACING, IHooks(hook));
    }

    /// range strictly on token side of price, so token-only; returns caller delta
    function addSingleSided(IPoolManager pm, PoolKey memory key, bool tokenIs0, uint256 amount)
        internal
        returns (BalanceDelta delta)
    {
        (, int24 tick,,) = pm.getSlot0(key.toId());
        int24 floored = tick / SPACING * SPACING;
        if (tick < 0 && tick % SPACING != 0) floored -= SPACING;
        (int24 lo, int24 hi) =
            tokenIs0 ? (floored + SPACING, TickMath.maxUsableTick(SPACING)) : (TickMath.minUsableTick(SPACING), floored);
        uint160 a = TickMath.getSqrtPriceAtTick(lo);
        uint160 b = TickMath.getSqrtPriceAtTick(hi);
        uint128 liq = tokenIs0
            ? LiquidityAmounts.getLiquidityForAmount0(a, b, amount)
            : LiquidityAmounts.getLiquidityForAmount1(a, b, amount);
        if (liq == 0) return delta;
        (delta,) = pm.modifyLiquidity(key, ModifyLiquidityParams(lo, hi, int256(uint256(liq)), 0), "");
    }

    function pay(IPoolManager pm, Currency c, uint256 amount) internal {
        if (amount == 0) return;
        pm.sync(c);
        IERC20(Currency.unwrap(c)).transfer(address(pm), amount);
        pm.settle();
    }

    /// hookData marks a settlement swap (zero fee) for the hook
    function swapUsdcIn(IPoolManager pm, PoolKey memory k, address usdc, uint256 amountIn, bytes memory hookData)
        internal
        returns (uint256 out)
    {
        bool usdcIs0 = Currency.unwrap(k.currency0) == usdc;
        BalanceDelta d = pm.swap(
            k,
            SwapParams(usdcIs0, -int256(amountIn), usdcIs0 ? TickMath.MIN_SQRT_PRICE + 1 : TickMath.MAX_SQRT_PRICE - 1),
            hookData
        );
        out = uint256(uint128(usdcIs0 ? d.amount1() : d.amount0()));
    }

    /// Swap USDC->agent token, lock tokens as single-sided POL, dust -> wallet. Caller settles usdcIn.
    function buybackToPOL(
        IPoolManager pm,
        address token,
        address usdc,
        address hook,
        address wallet,
        uint256 usdcIn,
        bytes memory hookData
    ) internal {
        PoolKey memory k = keyFor(token, usdc, hook);
        uint256 out = swapUsdcIn(pm, k, usdc, usdcIn, hookData);
        bool tokenIs0 = token < usdc;
        BalanceDelta d = addSingleSided(pm, k, tokenIs0, out);
        uint256 used = uint256(uint128(-(tokenIs0 ? d.amount0() : d.amount1())));
        if (out > used) pm.take(Currency.wrap(token), wallet, out - used);
    }
}
