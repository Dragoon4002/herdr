// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";

contract HToken is ERC20, Ownable {
    uint8 private immutable _decimals;
    mapping(address => bool) public isMinter;

    error NotMinter();

    event MinterSet(address indexed who, bool ok);

    constructor(string memory name_, string memory symbol_, uint8 decimals_)
        ERC20(name_, symbol_)
        Ownable(msg.sender)
    {
        _decimals = decimals_;
    }

    modifier onlyMinter() {
        if (!isMinter[msg.sender]) revert NotMinter();
        _;
    }

    function decimals() public view override returns (uint8) {
        return _decimals;
    }

    function setMinter(address who, bool ok) external onlyOwner {
        isMinter[who] = ok;
        emit MinterSet(who, ok);
    }

    function mint(address to, uint256 amount) external onlyMinter {
        _mint(to, amount);
    }

    function burnFrom(address from, uint256 amount) external onlyMinter {
        _burn(from, amount);
    }
}
