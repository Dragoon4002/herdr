// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {FundVault} from "./FundVault.sol";
import {HerdrVenue} from "./HerdrVenue.sol";

contract FundFactory {
    HerdrVenue public immutable venue;
    address public immutable asset;
    address[] private _funds;

    event FundCreated(address indexed vault, address indexed manager, string name, string symbol);

    constructor(HerdrVenue venue_, address asset_) {
        venue = venue_;
        asset = asset_;
    }

    function createFund(
        string calldata name,
        string calldata symbol,
        address executor,
        address[] calldata allowedAssets,
        uint256 tvlCap,
        uint16 maxTradeBps,
        string calldata uaid,
        string calldata decisionsTopic
    ) external returns (address vault) {
        vault = address(
            new FundVault(
                FundVault.Config(
                    name,
                    symbol,
                    msg.sender,
                    executor,
                    venue,
                    asset,
                    allowedAssets,
                    tvlCap,
                    maxTradeBps,
                    uaid,
                    decisionsTopic
                )
            )
        );
        _funds.push(vault);
        emit FundCreated(vault, msg.sender, name, symbol);
    }

    function funds() external view returns (address[] memory) {
        return _funds;
    }
}
