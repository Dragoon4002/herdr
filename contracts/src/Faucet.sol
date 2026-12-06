// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {HToken} from "./HToken.sol";

contract Faucet {
    uint256 public constant DRIP_AMOUNT = 10_000e6;
    uint256 public constant COOLDOWN = 1 days;

    HToken public immutable usdc;
    mapping(address => uint256) public lastDrip;

    error TooSoon(uint256 nextAt);

    event Dripped(address indexed to, uint256 amount);

    constructor(HToken usdc_) {
        usdc = usdc_;
    }

    function nextDripAt(address who) public view returns (uint256) {
        uint256 last = lastDrip[who];
        return last == 0 ? 0 : last + COOLDOWN;
    }

    function drip() external {
        uint256 nextAt = nextDripAt(msg.sender);
        if (block.timestamp < nextAt) revert TooSoon(nextAt);
        lastDrip[msg.sender] = block.timestamp;
        usdc.mint(msg.sender, DRIP_AMOUNT);
        emit Dripped(msg.sender, DRIP_AMOUNT);
    }
}
