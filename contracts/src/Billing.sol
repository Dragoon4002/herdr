// SPDX-License-Identifier: MIT
pragma solidity ^0.8.26;

import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {IPoolManager} from "@uniswap/v4-core/src/interfaces/IPoolManager.sol";
import {IUnlockCallback} from "@uniswap/v4-core/src/interfaces/callback/IUnlockCallback.sol";
import {Currency} from "@uniswap/v4-core/src/types/Currency.sol";
import {AgentRegistry} from "./AgentRegistry.sol";
import {PoolLib} from "./PoolLib.sol";

/// Hourly billing for hosted agent sessions: hirer escrows price × maxHours, biller charges elapsed hours.
contract Billing is Ownable, IUnlockCallback {
    uint256 public constant PAYOUT_BPS = 8000; // agent wallet
    uint256 public constant BUYBACK_BPS = 1500; // agent token buyback -> locked POL
    // remainder (5% + dust) -> treasury (owner)

    struct Session {
        address hirer;
        uint64 start;
        uint32 maxHours;
        bool closed;
        uint256 agentId;
        uint256 price; // frozen at open
        uint256 escrowed;
        uint256 charged;
    }

    IPoolManager public immutable poolManager;
    IERC20 public immutable usdc;
    address public immutable hook;
    AgentRegistry public immutable registry;
    address public biller;

    Session[] internal _sessions; // id = index + 1

    event SessionOpened(
        uint256 indexed sessionId,
        uint256 indexed agentId,
        address indexed hirer,
        uint256 price,
        uint32 maxHours,
        uint256 escrowed
    );
    event Charged(uint256 indexed sessionId, uint256 amount, uint256 payout, uint256 buyback, uint256 protocol);
    event SessionClosed(uint256 indexed sessionId, uint256 refund);
    event BillerSet(address biller);

    error Unauthorized();
    error Closed();

    constructor(IPoolManager pm, address usdc_, address hook_, AgentRegistry registry_, address biller_, address owner_)
        Ownable(owner_)
    {
        poolManager = pm;
        usdc = IERC20(usdc_);
        hook = hook_;
        registry = registry_;
        biller = biller_;
    }

    function setBiller(address b) external onlyOwner {
        biller = b;
        emit BillerSet(b);
    }

    function open(uint256 agentId, uint32 maxHours) external returns (uint256 id) {
        uint256 price = registry.pricePerHour(agentId);
        require(price > 0 && maxHours > 0, "args");
        uint256 escrowed = price * maxHours;
        usdc.transferFrom(msg.sender, address(this), escrowed);
        _sessions.push(Session(msg.sender, uint64(block.timestamp), maxHours, false, agentId, price, escrowed, 0));
        id = _sessions.length;
        emit SessionOpened(id, agentId, msg.sender, price, maxHours, escrowed);
    }

    function charge(uint256 id) external returns (uint256) {
        if (msg.sender != biller) revert Unauthorized();
        return _charge(id);
    }

    /// Hirer may close only once maxHours elapsed, so a running sandbox can't skip its bill.
    function close(uint256 id) external {
        Session storage s = _sessions[id - 1];
        if (
            msg.sender != biller
                && !(msg.sender == s.hirer && block.timestamp >= s.start + uint256(s.maxHours) * 1 hours)
        ) {
            revert Unauthorized();
        }
        _charge(id);
        s.closed = true;
        uint256 refund = s.escrowed - s.charged;
        if (refund > 0) usdc.transfer(s.hirer, refund);
        emit SessionClosed(id, refund);
    }

    /// cumulative charge due now: price × ceil(elapsed / 1h), capped at escrow
    function due(uint256 id) public view returns (uint256) {
        Session storage s = _sessions[id - 1];
        uint256 h = (block.timestamp - s.start + 1 hours - 1) / 1 hours;
        uint256 d = s.price * h;
        return d < s.escrowed ? d : s.escrowed;
    }

    function getSession(uint256 id) external view returns (Session memory) {
        return _sessions[id - 1];
    }

    function sessionCount() external view returns (uint256) {
        return _sessions.length;
    }

    function _charge(uint256 id) internal returns (uint256 amount) {
        Session storage s = _sessions[id - 1];
        if (s.closed) revert Closed();
        uint256 d = due(id);
        amount = d - s.charged;
        if (amount == 0) return 0;
        s.charged = d;
        AgentRegistry.Agent memory ag = registry.agent(s.agentId);
        uint256 payout = amount * PAYOUT_BPS / 10_000;
        uint256 buy = amount * BUYBACK_BPS / 10_000;
        uint256 protocol = amount - payout - buy;
        usdc.transfer(ag.wallet, payout);
        if (buy > 0) poolManager.unlock(abi.encode(id, ag.token, ag.wallet, buy));
        usdc.transfer(owner(), protocol);
        emit Charged(id, amount, payout, buy, protocol);
    }

    function unlockCallback(bytes calldata data) external returns (bytes memory) {
        if (msg.sender != address(poolManager)) revert Unauthorized();
        (uint256 id, address token, address wallet, uint256 buy) =
            abi.decode(data, (uint256, address, address, uint256));
        PoolLib.buybackToPOL(poolManager, token, address(usdc), hook, wallet, buy, abi.encode(id));
        PoolLib.pay(poolManager, Currency.wrap(address(usdc)), buy);
        return "";
    }
}
