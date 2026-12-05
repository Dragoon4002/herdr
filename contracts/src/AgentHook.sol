// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {IHooks} from "@uniswap/v4-core/src/interfaces/IHooks.sol";
import {Hooks} from "@uniswap/v4-core/src/libraries/Hooks.sol";
import {LPFeeLibrary} from "@uniswap/v4-core/src/libraries/LPFeeLibrary.sol";
import {StateLibrary} from "@uniswap/v4-core/src/libraries/StateLibrary.sol";
import {PoolKey} from "@uniswap/v4-core/src/types/PoolKey.sol";
import {PoolId, PoolIdLibrary} from "@uniswap/v4-core/src/types/PoolId.sol";
import {Currency} from "@uniswap/v4-core/src/types/Currency.sol";
import {BalanceDelta} from "@uniswap/v4-core/src/types/BalanceDelta.sol";
import {BeforeSwapDelta, BeforeSwapDeltaLibrary} from "@uniswap/v4-core/src/types/BeforeSwapDelta.sol";
import {ModifyLiquidityParams, SwapParams} from "@uniswap/v4-core/src/types/PoolOperation.sol";

interface IAgentInfo {
    function agentOfToken(address token) external view returns (uint256);
    function reputation(uint256 id) external view returns (uint8);
    function isOperator(uint256 id, address a) external view returns (bool);
}

interface IPending {
    function pending(uint256 agentId) external view returns (uint256);
}

contract AgentHook is IHooks {
    using StateLibrary for IPoolManager;
    using PoolIdLibrary for PoolKey;

    uint24 public constant MIN_FEE = 500; // 0.05% at rep 100
    uint24 public constant MAX_FEE = 10_000; // 1% at rep 0
    uint24 public constant BASE_FEE = 3000; // non-agent pools (PLAT)
    uint256 public constant CUT_BPS = 10; // 0.1% protocol cut -> resolver reward pool

    IPoolManager public immutable poolManager;
    address public immutable owner;
    IAgentInfo public registry;
    address public escrow;
    address public billing;
    address public factory;
    address public rewardPool;
    Currency public usdc;

    struct Obs {
        uint32 ts;
        int24 tick;
        int56 tickCumulative;
    }

    mapping(PoolId => Obs) public obs;

    event Buyback(uint256 indexed taskId, uint256 indexed agentId, uint256 usdcIn, uint256 tokensOut);
    event SessionBuyback(uint256 indexed sessionId, uint256 indexed agentId, uint256 usdcIn, uint256 tokensOut);
    event ProtocolCut(PoolId indexed poolId, uint256 amount);
    event POLAdded(PoolId indexed poolId, address indexed by, int24 tickLower, int24 tickUpper, int256 liquidity);

    error NotPoolManager();
    error InsiderLocked();
    error POLLocked();
    error Unused();

    modifier onlyPM() {
        if (msg.sender != address(poolManager)) revert NotPoolManager();
        _;
    }

    constructor(IPoolManager pm, address owner_) {
        poolManager = pm;
        owner = owner_;
        Hooks.validateHookPermissions(
            this,
            Hooks.Permissions({
                beforeInitialize: false,
                afterInitialize: false,
                beforeAddLiquidity: true,
                afterAddLiquidity: false,
                beforeRemoveLiquidity: true,
                afterRemoveLiquidity: false,
                beforeSwap: true,
                afterSwap: true,
                beforeDonate: false,
                afterDonate: false,
                beforeSwapReturnDelta: false,
                afterSwapReturnDelta: true,
                afterAddLiquidityReturnDelta: false,
                afterRemoveLiquidityReturnDelta: false
            })
        );
    }

    /// One-shot wiring (hook address is mined first).
    function setup(
        address registry_,
        address escrow_,
        address billing_,
        address factory_,
        address rewardPool_,
        address usdc_
    ) external {
        require(msg.sender == owner && address(registry) == address(0), "setup");
        registry = IAgentInfo(registry_);
        escrow = escrow_;
        billing = billing_;
        factory = factory_;
        rewardPool = rewardPool_;
        usdc = Currency.wrap(usdc_);
    }

    function agentOf(PoolKey calldata key) public view returns (uint256) {
        Currency t = key.currency0 == usdc ? key.currency1 : key.currency0;
        return registry.agentOfToken(Currency.unwrap(t));
    }

    function feeFor(uint256 agentId) public view returns (uint24) {
        if (agentId == 0) return BASE_FEE;
        return MAX_FEE - uint24(uint256(MAX_FEE - MIN_FEE) * registry.reputation(agentId) / 100);
    }

    function _isSettlement(address sender, bytes calldata hookData) internal view returns (bool) {
        return (sender == escrow || sender == billing) && hookData.length == 32;
    }

    function beforeSwap(address sender, PoolKey calldata key, SwapParams calldata, bytes calldata hookData)
        external
        onlyPM
        returns (bytes4, BeforeSwapDelta, uint24)
    {
        // settlement swap: zero fee, no insider check (tx.origin may be an approving owner)
        if (_isSettlement(sender, hookData)) {
            return (IHooks.beforeSwap.selector, BeforeSwapDeltaLibrary.ZERO_DELTA, LPFeeLibrary.OVERRIDE_FEE_FLAG);
        }
        uint256 id = agentOf(key);
        if (
            id != 0 && IPending(escrow).pending(id) > 0
                && (registry.isOperator(id, tx.origin) || registry.isOperator(id, sender))
        ) revert InsiderLocked();
        return
            (IHooks.beforeSwap.selector, BeforeSwapDeltaLibrary.ZERO_DELTA, feeFor(id) | LPFeeLibrary.OVERRIDE_FEE_FLAG);
    }

    function afterSwap(
        address sender,
        PoolKey calldata key,
        SwapParams calldata params,
        BalanceDelta delta,
        bytes calldata hookData
    ) external onlyPM returns (bytes4, int128) {
        PoolId pid = key.toId();
        _observe(pid);

        bool usdcIs0 = key.currency0 == usdc;
        if (_isSettlement(sender, hookData)) {
            int128 u = usdcIs0 ? delta.amount0() : delta.amount1();
            int128 t = usdcIs0 ? delta.amount1() : delta.amount0();
            // separate events: task and session ids overlap
            if (sender == billing) {
                emit SessionBuyback(abi.decode(hookData, (uint256)), agentOf(key), _abs(u), _abs(t));
            } else {
                emit Buyback(abi.decode(hookData, (uint256)), agentOf(key), _abs(u), _abs(t));
            }
            return (IHooks.afterSwap.selector, 0);
        }

        // cut only when unspecified side is USDC so reward pool stays USDC
        bool specifiedIs0 = (params.amountSpecified < 0) == params.zeroForOne;
        if (specifiedIs0 == usdcIs0) return (IHooks.afterSwap.selector, 0);
        uint256 cut = _abs(usdcIs0 ? delta.amount0() : delta.amount1()) * CUT_BPS / 10_000;
        // PM may not hold USDC yet (first-ever swap is exact-out buy, input unpaid): skip
        if (cut == 0 || usdc.balanceOf(address(poolManager)) < cut) return (IHooks.afterSwap.selector, 0);
        poolManager.take(usdc, rewardPool, cut);
        emit ProtocolCut(pid, cut);
        return (IHooks.afterSwap.selector, int128(int256(cut)));
    }

    function beforeAddLiquidity(address sender, PoolKey calldata key, ModifyLiquidityParams calldata p, bytes calldata)
        external
        onlyPM
        returns (bytes4)
    {
        if (sender == escrow || sender == billing || sender == factory) {
            emit POLAdded(key.toId(), sender, p.tickLower, p.tickUpper, p.liquidityDelta);
        }
        return IHooks.beforeAddLiquidity.selector;
    }

    /// Protocol-owned liquidity is locked forever.
    function beforeRemoveLiquidity(address sender, PoolKey calldata, ModifyLiquidityParams calldata, bytes calldata)
        external
        view
        onlyPM
        returns (bytes4)
    {
        if (sender == escrow || sender == billing || sender == factory) revert POLLocked();
        return IHooks.beforeRemoveLiquidity.selector;
    }

    /// TWAP tick over [since, now] = (cum(now) - cum(since)) / dt. Read via obs + current tick.
    function _observe(PoolId pid) internal {
        Obs storage o = obs[pid];
        if (o.ts != 0) o.tickCumulative += int56(o.tick) * int56(uint56(block.timestamp - o.ts));
        (, int24 tick,,) = poolManager.getSlot0(pid);
        o.tick = tick;
        o.ts = uint32(block.timestamp);
    }

    function _abs(int128 x) internal pure returns (uint256) {
        return uint256(uint128(x < 0 ? -x : x));
    }

    // unused callbacks: flags off
    function beforeInitialize(address, PoolKey calldata, uint160) external pure returns (bytes4) {
        revert Unused();
    }

    function afterInitialize(address, PoolKey calldata, uint160, int24) external pure returns (bytes4) {
        revert Unused();
    }

    function afterAddLiquidity(
        address,
        PoolKey calldata,
        ModifyLiquidityParams calldata,
        BalanceDelta,
        BalanceDelta,
        bytes calldata
    ) external pure returns (bytes4, BalanceDelta) {
        revert Unused();
    }

    function afterRemoveLiquidity(
        address,
        PoolKey calldata,
        ModifyLiquidityParams calldata,
        BalanceDelta,
        BalanceDelta,
        bytes calldata
    ) external pure returns (bytes4, BalanceDelta) {
        revert Unused();
    }

    function beforeDonate(address, PoolKey calldata, uint256, uint256, bytes calldata) external pure returns (bytes4) {
        revert Unused();
    }

    function afterDonate(address, PoolKey calldata, uint256, uint256, bytes calldata) external pure returns (bytes4) {
        revert Unused();
    }
}
