// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";

contract PriceOracle is Ownable {
    uint256 public constant maxJumpBps = 1000;
    uint256 public constant maxAge = 1800;
    uint256 public constant USD_ONE = 1e8;

    struct Quote {
        uint256 px;
        uint256 updatedAt;
    }

    address public immutable usd;
    address public poster;
    mapping(address => Quote) private _quotes;

    error NotPoster();
    error LengthMismatch();
    error ZeroPrice(address asset);
    error PriceJump(address asset, uint256 previous, uint256 next);
    error StalePrice(address asset);

    event PricesSet(address[] assets, uint256[] prices, uint256 ts);
    event PosterSet(address poster);

    constructor(address usd_, address poster_) Ownable(msg.sender) {
        usd = usd_;
        poster = poster_;
    }

    function setPoster(address poster_) external onlyOwner {
        poster = poster_;
        emit PosterSet(poster_);
    }

    function setPrices(address[] calldata assets, uint256[] calldata prices) external {
        if (msg.sender != poster) revert NotPoster();
        _store(assets, prices, true);
    }

    function forcePrices(address[] calldata assets, uint256[] calldata prices) external onlyOwner {
        _store(assets, prices, false);
    }

    function price(address asset) public view returns (uint256 px, uint256 updatedAt) {
        if (asset == usd) return (USD_ONE, block.timestamp);
        Quote memory q = _quotes[asset];
        return (q.px, q.updatedAt);
    }

    function freshPrice(address asset) external view returns (uint256 px) {
        (uint256 p, uint256 at) = price(asset);
        if (p == 0 || block.timestamp - at > maxAge) revert StalePrice(asset);
        return p;
    }

    function _store(address[] calldata assets, uint256[] calldata prices, bool checkJump) private {
        if (assets.length != prices.length) revert LengthMismatch();
        for (uint256 i; i < assets.length; ++i) {
            uint256 next = prices[i];
            if (next == 0) revert ZeroPrice(assets[i]);
            if (checkJump) _checkJump(assets[i], next);
            _quotes[assets[i]] = Quote(next, block.timestamp);
        }
        emit PricesSet(assets, prices, block.timestamp);
    }

    function _checkJump(address asset, uint256 next) private view {
        uint256 prev = _quotes[asset].px;
        if (prev == 0) return;
        uint256 delta = next > prev ? next - prev : prev - next;
        if (delta * 10_000 > prev * maxJumpBps) revert PriceJump(asset, prev, next);
    }
}
