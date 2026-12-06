// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {IERC20Metadata} from "@openzeppelin/contracts/token/ERC20/extensions/IERC20Metadata.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {Math} from "@openzeppelin/contracts/utils/math/Math.sol";
import {HerdrVenue} from "./HerdrVenue.sol";
import {PriceOracle} from "./PriceOracle.sol";

contract FundVault is ERC20, ReentrancyGuard {
    using SafeERC20 for IERC20;

    struct Config {
        string name;
        string symbol;
        address manager;
        address executor;
        HerdrVenue venue;
        address asset;
        address[] allowedAssets;
        uint256 tvlCap;
        uint16 maxTradeBps;
        string uaid;
        string decisionsTopic;
    }

    uint256 public constant MIN_DEPOSIT = 1e6;
    uint256 private constant BPS = 10_000;
    uint256 private constant USD = 1e8;
    // Virtual $0.00000001 at $1/share blunts first-deposit share inflation.
    uint256 private constant VIRTUAL_USD = 1;
    uint256 private constant VIRTUAL_SHARES = 1e10;

    address public immutable asset;
    address public immutable manager;
    HerdrVenue public immutable venue;
    PriceOracle public immutable oracle;
    uint256 public immutable tvlCap;
    uint16 public immutable maxTradeBps;

    address public executor;
    bool public paused;
    string public uaid;
    string public decisionsTopic;

    address[] private _allowed;
    mapping(address => bool) public isAllowed;

    address[] private _investors;
    // 1-based slot in _investors so removal is O(1) swap-and-pop.
    mapping(address => uint256) private _investorSlot;

    address[] private _queue;
    mapping(address => bool) private _queued;
    mapping(address => uint256) private _pendingDeposit;
    mapping(address => uint256) private _pendingRedeem;
    uint256 private _totalPendingDeposit;
    uint256 private _totalPendingRedeem;

    error NotManager();
    error NotExecutor();
    error NotInvestor();
    error IsPaused();
    error InvalidConfig();
    error ZeroAmount();
    error BelowMinimum();
    error TvlCapExceeded();
    error NothingPending();
    error AssetNotAllowed();
    error InsufficientBalance();
    error TradeTooLarge(uint256 valueUsd, uint256 limitUsd);

    event DepositRequested(address indexed investor, uint256 usdcAmount);
    event DepositCancelled(address indexed investor, uint256 usdcAmount);
    event RedeemRequested(address indexed investor, uint256 shares);
    event Settled(uint256 navUsd, uint256 sharePriceUsd, uint256 deposits, uint256 redemptions, uint256 ts);
    event Traded(bytes32 indexed decisionId, address tokenIn, address tokenOut, uint256 amountIn, uint256 amountOut);
    event EmergencyExit(address indexed investor, uint256 shares);
    event PausedSet(bool paused);
    event ExecutorSet(address executor);
    event IdentitySet(string uaid, string decisionsTopic);
    event InvestorSet(address indexed investor, bool allowed);

    modifier onlyManager() {
        if (msg.sender != manager) revert NotManager();
        _;
    }

    constructor(Config memory c) ERC20(c.name, c.symbol) {
        if (c.maxTradeBps == 0 || c.maxTradeBps > BPS || c.manager == address(0)) revert InvalidConfig();
        (asset, manager, executor, venue, oracle) = (c.asset, c.manager, c.executor, c.venue, c.venue.oracle());
        (tvlCap, maxTradeBps, uaid, decisionsTopic) = (c.tvlCap, c.maxTradeBps, c.uaid, c.decisionsTopic);
        _allow(c.asset);
        for (uint256 i; i < c.allowedAssets.length; ++i) {
            _allow(c.allowedAssets[i]);
        }
        _setInvestor(c.manager, true);
    }

    // ---- views ----

    function allowedAssets() external view returns (address[] memory) {
        return _allowed;
    }

    function navUsd() public view returns (uint256) {
        return _nav(false);
    }

    function sharePriceUsd() public view returns (uint256) {
        uint256 supply = totalSupply();
        return supply == 0 ? USD : navUsd() * 1e18 / supply;
    }

    function holdings()
        external
        view
        returns (address[] memory tokens, uint256[] memory balances, uint256[] memory valuesUsd)
    {
        tokens = _allowed;
        balances = new uint256[](tokens.length);
        valuesUsd = new uint256[](tokens.length);
        for (uint256 i; i < tokens.length; ++i) {
            balances[i] = _freeBalance(tokens[i]);
            valuesUsd[i] = _value(tokens[i], balances[i], false);
        }
    }

    function isInvestor(address account) public view returns (bool) {
        return _investorSlot[account] != 0;
    }

    function investors() external view returns (address[] memory) {
        return _investors;
    }

    function pendingOf(address investor) external view returns (uint256 depositUsdc, uint256 redeemShares) {
        return (_pendingDeposit[investor], _pendingRedeem[investor]);
    }

    function pendingTotals() external view returns (uint256 depositUsdc, uint256 redeemShares, uint256 investors) {
        return (_totalPendingDeposit, _totalPendingRedeem, _queue.length);
    }

    // ---- investors ----

    // Only deposits are gated: redeem, cancel and emergency exit stay open so holders can always leave.
    function requestDeposit(uint256 usdcAmount) external nonReentrant {
        if (!isInvestor(msg.sender)) revert NotInvestor();
        if (usdcAmount < MIN_DEPOSIT) revert BelowMinimum();
        if (tvlCap != 0 && _toAsset(navUsd()) + _totalPendingDeposit + usdcAmount > tvlCap) revert TvlCapExceeded();
        IERC20(asset).safeTransferFrom(msg.sender, address(this), usdcAmount);
        _enqueue(msg.sender);
        _pendingDeposit[msg.sender] += usdcAmount;
        _totalPendingDeposit += usdcAmount;
        emit DepositRequested(msg.sender, usdcAmount);
    }

    function cancelDeposit() external nonReentrant {
        uint256 amount = _pendingDeposit[msg.sender];
        if (amount == 0) revert NothingPending();
        delete _pendingDeposit[msg.sender];
        _totalPendingDeposit -= amount;
        IERC20(asset).safeTransfer(msg.sender, amount);
        emit DepositCancelled(msg.sender, amount);
    }

    function requestRedeem(uint256 shares) external nonReentrant {
        if (shares == 0) revert ZeroAmount();
        _transfer(msg.sender, address(this), shares);
        _enqueue(msg.sender);
        _pendingRedeem[msg.sender] += shares;
        _totalPendingRedeem += shares;
        emit RedeemRequested(msg.sender, shares);
    }

    // Needs no oracle and ignores pause so investors can always leave in kind.
    function emergencyExit(uint256 shares) external nonReentrant {
        if (shares == 0) revert ZeroAmount();
        uint256 supply = totalSupply();
        _burn(msg.sender, shares);
        for (uint256 i; i < _allowed.length; ++i) {
            address token = _allowed[i];
            uint256 amount = _freeBalance(token) * shares / supply;
            if (amount > 0) IERC20(token).safeTransfer(msg.sender, amount);
        }
        emit EmergencyExit(msg.sender, shares);
    }

    // ---- settlement ----

    function settle() external nonReentrant {
        uint256 nav = _nav(true);
        uint256 supply = totalSupply();
        address[] memory queue = _queue;
        uint256 deposits = _mintDeposits(queue, nav, supply);
        uint256 redemptions = _payRedemptions(queue, nav, supply);
        for (uint256 i; i < queue.length; ++i) {
            delete _queued[queue[i]];
        }
        delete _queue;
        emit Settled(_nav(true), sharePriceUsd(), deposits, redemptions, block.timestamp);
    }

    function _mintDeposits(address[] memory queue, uint256 nav, uint256 supply) private returns (uint256 count) {
        for (uint256 i; i < queue.length; ++i) {
            uint256 amount = _pendingDeposit[queue[i]];
            if (amount == 0) continue;
            delete _pendingDeposit[queue[i]];
            _mint(queue[i], _value(asset, amount, true) * (supply + VIRTUAL_SHARES) / (nav + VIRTUAL_USD));
            ++count;
        }
        _totalPendingDeposit = 0;
    }

    function _payRedemptions(address[] memory queue, uint256 nav, uint256 supply) private returns (uint256 count) {
        uint256 owed = _assetsFor(_totalPendingRedeem, nav, supply);
        if (owed == 0) return 0;
        uint256 cash = Math.min(_raiseCash(owed), owed);
        for (uint256 i; i < queue.length; ++i) {
            uint256 shares = _pendingRedeem[queue[i]];
            if (shares == 0) continue;
            delete _pendingRedeem[queue[i]];
            IERC20(asset).safeTransfer(queue[i], _assetsFor(shares, nav, supply) * cash / owed);
            ++count;
        }
        _burn(address(this), _totalPendingRedeem);
        _totalPendingRedeem = 0;
    }

    // Sells the same fraction of every non-cash holding, grossed up for the venue fee.
    function _raiseCash(uint256 owed) private returns (uint256) {
        uint256 cash = IERC20(asset).balanceOf(address(this));
        if (cash >= owed) return cash;
        uint256 shortUsd = _value(asset, owed - cash, true);
        uint256 otherUsd = _nav(true) - _value(asset, cash, true);
        if (otherUsd == 0) return cash;
        uint256 den = otherUsd * (BPS - venue.feeBps() - 1);
        for (uint256 i; i < _allowed.length; ++i) {
            address token = _allowed[i];
            uint256 bal = IERC20(token).balanceOf(address(this));
            if (token == asset || bal == 0) continue;
            uint256 sell = Math.min(bal, Math.mulDiv(bal, shortUsd * BPS, den, Math.Rounding.Ceil));
            venue.swap(token, asset, sell, 0);
        }
        return IERC20(asset).balanceOf(address(this));
    }

    // ---- executor ----

    function trade(address tokenIn, address tokenOut, uint256 amountIn, uint256 minOut, bytes32 decisionId)
        external
        nonReentrant
        returns (uint256 amountOut)
    {
        if (msg.sender != executor) revert NotExecutor();
        if (paused) revert IsPaused();
        if (!isAllowed[tokenIn] || !isAllowed[tokenOut]) revert AssetNotAllowed();
        if (amountIn == 0 || amountIn > _freeBalance(tokenIn)) revert InsufficientBalance();
        uint256 valueUsd = _value(tokenIn, amountIn, true);
        uint256 limitUsd = _nav(true) * maxTradeBps / BPS;
        if (valueUsd > limitUsd) revert TradeTooLarge(valueUsd, limitUsd);
        amountOut = venue.swap(tokenIn, tokenOut, amountIn, minOut);
        emit Traded(decisionId, tokenIn, tokenOut, amountIn, amountOut);
    }

    // ---- manager (no asset movement) ----

    function setPaused(bool p) external onlyManager {
        paused = p;
        emit PausedSet(p);
    }

    function setExecutor(address e) external onlyManager {
        executor = e;
        emit ExecutorSet(e);
    }

    function setIdentity(string calldata uaid_, string calldata decisionsTopic_) external onlyManager {
        (uaid, decisionsTopic) = (uaid_, decisionsTopic_);
        emit IdentitySet(uaid_, decisionsTopic_);
    }

    function setInvestor(address investor, bool allowed) external onlyManager {
        _setInvestor(investor, allowed);
    }

    // ---- internals ----

    function _setInvestor(address investor, bool allowed) private {
        if (investor == address(0)) revert InvalidConfig();
        uint256 slot = _investorSlot[investor];
        if (allowed == (slot != 0)) return;
        if (allowed) {
            _investors.push(investor);
            _investorSlot[investor] = _investors.length;
        } else {
            address last = _investors[_investors.length - 1];
            _investors[slot - 1] = last;
            _investorSlot[last] = slot;
            _investors.pop();
            delete _investorSlot[investor];
        }
        emit InvestorSet(investor, allowed);
    }

    function _allow(address token) private {
        if (token == address(0)) revert InvalidConfig();
        if (isAllowed[token]) return;
        isAllowed[token] = true;
        _allowed.push(token);
    }

    function _enqueue(address investor) private {
        if (_queued[investor]) return;
        _queued[investor] = true;
        _queue.push(investor);
    }

    function _freeBalance(address token) private view returns (uint256) {
        uint256 bal = IERC20(token).balanceOf(address(this));
        return token == asset ? bal - _totalPendingDeposit : bal;
    }

    function _nav(bool fresh) private view returns (uint256 total) {
        for (uint256 i; i < _allowed.length; ++i) {
            total += _value(_allowed[i], _freeBalance(_allowed[i]), fresh);
        }
    }

    function _value(address token, uint256 amount, bool fresh) private view returns (uint256) {
        uint256 px;
        if (fresh) px = oracle.freshPrice(token);
        else (px,) = oracle.price(token);
        return amount * px / 10 ** IERC20Metadata(token).decimals();
    }

    function _assetsFor(uint256 shares, uint256 nav, uint256 supply) private view returns (uint256) {
        return _toAsset(shares * (nav + VIRTUAL_USD) / (supply + VIRTUAL_SHARES));
    }

    function _toAsset(uint256 usd) private view returns (uint256) {
        return usd * 10 ** IERC20Metadata(asset).decimals() / USD;
    }
}
