// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {IUnlockCallback} from "@uniswap/v4-core/src/interfaces/callback/IUnlockCallback.sol";
import {TickMath} from "@uniswap/v4-core/src/libraries/TickMath.sol";
import {PoolKey} from "@uniswap/v4-core/src/types/PoolKey.sol";
import {PoolId, PoolIdLibrary} from "@uniswap/v4-core/src/types/PoolId.sol";
import {BalanceDelta} from "@uniswap/v4-core/src/types/BalanceDelta.sol";
import {AgentToken} from "./AgentToken.sol";
import {PoolLib} from "./PoolLib.sol";

/// Deploys agent ERC20s and launches TOKEN/USDC dynamic-fee pools on AgentHook,
/// seeded with single-sided token liquidity owned (and locked) by this factory.
contract AgentTokenFactory is Ownable, IUnlockCallback {
    using PoolIdLibrary for PoolKey;

    uint256 public constant SUPPLY = 1_000_000_000 ether;
    uint256 public constant POOL_SHARE_BPS = 5000; // rest -> agent wallet
    int24 public constant START_TICK = 322_380; // ~0.01 USDC per 18-dec token (sign by sort order)

    IPoolManager public immutable poolManager;
    address public immutable hook;
    address public immutable usdc;
    address public registry;

    event PoolLaunched(address indexed token, PoolId indexed poolId, uint256 seeded);

    constructor(IPoolManager pm, address hook_, address usdc_, address owner_) Ownable(owner_) {
        poolManager = pm;
        hook = hook_;
        usdc = usdc_;
    }

    function setRegistry(address r) external onlyOwner {
        registry = r;
    }

    function keyFor(address token) public view returns (PoolKey memory) {
        return PoolLib.keyFor(token, usdc, hook);
    }

    function poolIdOf(address token) external view returns (bytes32) {
        return PoolId.unwrap(keyFor(token).toId());
    }

    function createAgentToken(string calldata name, string calldata symbol, address wallet)
        external
        returns (address token, bytes32 poolId)
    {
        require(msg.sender == registry, "registry");
        token = address(new AgentToken(name, symbol, SUPPLY));
        uint256 seed = SUPPLY * POOL_SHARE_BPS / 10_000;
        IERC20(token).transfer(wallet, SUPPLY - seed);
        poolId = _launch(token, seed);
    }

    /// Launch a pool for an existing token (PLAT). Pulls `amount` from caller.
    function launch(address token, uint256 amount) external onlyOwner returns (bytes32) {
        IERC20(token).transferFrom(msg.sender, address(this), amount);
        return _launch(token, amount);
    }

    function _launch(address token, uint256 amount) internal returns (bytes32) {
        PoolKey memory key = keyFor(token);
        bool tokenIs0 = token < usdc;
        poolManager.initialize(key, TickMath.getSqrtPriceAtTick(tokenIs0 ? -START_TICK : START_TICK));
        poolManager.unlock(abi.encode(key, tokenIs0, amount));
        emit PoolLaunched(token, key.toId(), amount);
        return PoolId.unwrap(key.toId());
    }

    function unlockCallback(bytes calldata data) external returns (bytes memory) {
        require(msg.sender == address(poolManager), "pm");
        (PoolKey memory key, bool tokenIs0, uint256 amount) = abi.decode(data, (PoolKey, bool, uint256));
        BalanceDelta d = PoolLib.addSingleSided(poolManager, key, tokenIs0, amount);
        int128 owed = tokenIs0 ? d.amount0() : d.amount1();
        PoolLib.pay(poolManager, tokenIs0 ? key.currency0 : key.currency1, uint256(uint128(-owed)));
        return "";
    }
}
