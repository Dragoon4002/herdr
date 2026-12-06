// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Script} from "forge-std/Script.sol";
import {FundFactory} from "../src/FundFactory.sol";
import {HerdrVenue} from "../src/HerdrVenue.sol";

// Vault code lives inside the factory, so a FundVault change ships as a new factory over the existing tokens/oracle/venue:
//   forge script script/DeployFactory.s.sol --rpc-url $HEDERA_TESTNET_RPC --private-key $HEDERA_TESTNET_OPERATOR_KEY \
//     --broadcast --legacy --slow --gas-estimate-multiplier 110
contract DeployFactory is Script {
    function run() external returns (FundFactory factory) {
        string memory path = string.concat(vm.projectRoot(), "/deployments/testnet.json");
        string memory json = vm.readFile(path);
        HerdrVenue venue = HerdrVenue(vm.parseJsonAddress(json, ".venue"));
        address asset = vm.parseJsonAddress(json, ".tokens[0].address");
        vm.startBroadcast();
        factory = new FundFactory(venue, asset);
        vm.stopBroadcast();
        vm.writeJson(vm.toString(address(factory)), path, ".factory");
    }
}
