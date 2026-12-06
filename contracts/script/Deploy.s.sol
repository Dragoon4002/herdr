// SPDX-License-Identifier: MIT
pragma solidity 0.8.24;

import {Script} from "forge-std/Script.sol";
import {HToken} from "../src/HToken.sol";
import {PriceOracle} from "../src/PriceOracle.sol";
import {HerdrVenue} from "../src/HerdrVenue.sol";
import {Faucet} from "../src/Faucet.sol";
import {FundFactory} from "../src/FundFactory.sol";

// Hedera bills >=80% of the gas limit and hashio is picky about fee fields, so broadcast with:
//   forge script script/Deploy.s.sol --rpc-url $HEDERA_TESTNET_RPC --private-key $HEDERA_TESTNET_OPERATOR_KEY \
//     --broadcast --legacy --slow --gas-estimate-multiplier 110
// Then seed prices: cast send $(jq -r .oracle deployments/testnet.json) $(script/prices.sh) --rpc-url ... --legacy
contract Deploy is Script {
    struct TokenSpec {
        string symbol;
        uint8 decimals;
        string kind;
        string source;
    }

    struct Deployed {
        HToken[] tokens;
        PriceOracle oracle;
        HerdrVenue venue;
        Faucet faucet;
        FundFactory factory;
    }

    function run() external returns (Deployed memory d) {
        TokenSpec[] memory specs = tokenSpecs();
        vm.startBroadcast();
        d = _deploy(specs, msg.sender);
        vm.stopBroadcast();
        vm.writeFile(_outPath(), _json(specs, d));
    }

    function _deploy(TokenSpec[] memory specs, address deployer) private returns (Deployed memory d) {
        d.tokens = new HToken[](specs.length);
        for (uint256 i; i < specs.length; ++i) {
            d.tokens[i] = new HToken(string.concat("Herdr ", specs[i].symbol), specs[i].symbol, specs[i].decimals);
        }
        d.oracle = new PriceOracle(address(d.tokens[0]), deployer);
        d.venue = new HerdrVenue(d.oracle);
        d.faucet = new Faucet(d.tokens[0]);
        d.factory = new FundFactory(d.venue, address(d.tokens[0]));
        for (uint256 i; i < specs.length; ++i) {
            d.tokens[i].setMinter(address(d.venue), true);
        }
        d.tokens[0].setMinter(address(d.faucet), true);
    }

    function tokenSpecs() public pure returns (TokenSpec[] memory s) {
        s = new TokenSpec[](13);
        s[0] = TokenSpec("hUSDC", 6, "stable", "");
        s[1] = TokenSpec("hHBAR", 18, "crypto", "HBAR");
        s[2] = TokenSpec("hBTC", 18, "crypto", "BTC");
        s[3] = TokenSpec("hETH", 18, "crypto", "ETH");
        s[4] = TokenSpec("hSOL", 18, "crypto", "SOL");
        s[5] = TokenSpec("hNVDA", 18, "stock", "xyz:NVDA");
        s[6] = TokenSpec("hAAPL", 18, "stock", "xyz:AAPL");
        s[7] = TokenSpec("hTSLA", 18, "stock", "xyz:TSLA");
        s[8] = TokenSpec("hMSFT", 18, "stock", "xyz:MSFT");
        s[9] = TokenSpec("hGOOGL", 18, "stock", "xyz:GOOGL");
        s[10] = TokenSpec("hAMZN", 18, "stock", "xyz:AMZN");
        s[11] = TokenSpec("hSP500", 18, "index", "xyz:SP500");
        s[12] = TokenSpec("hNDX", 18, "index", "xyz:XYZ100");
    }

    function _outPath() private returns (string memory) {
        string memory dir = string.concat(vm.projectRoot(), "/deployments/");
        vm.createDir(dir, true);
        string memory name = block.chainid == 296 ? "testnet" : vm.toString(block.chainid);
        return string.concat(dir, name, ".json");
    }

    function _json(TokenSpec[] memory specs, Deployed memory d) private view returns (string memory) {
        string memory head = string.concat(
            '{"chainId":',
            vm.toString(block.chainid),
            ',"rpc":"https://testnet.hashio.io/api","mirror":"https://testnet.mirrornode.hedera.com","hashscan":"https://hashscan.io/testnet",'
        );
        string memory addrs = string.concat(
            '"oracle":"',
            vm.toString(address(d.oracle)),
            '","venue":"',
            vm.toString(address(d.venue)),
            '","factory":"',
            vm.toString(address(d.factory)),
            '","faucet":"',
            vm.toString(address(d.faucet)),
            '","pricesTopic":"",'
        );
        return string.concat(head, addrs, '"tokens":[', _tokensJson(specs, d.tokens), "]}\n");
    }

    function _tokensJson(TokenSpec[] memory specs, HToken[] memory tokens) private pure returns (string memory out) {
        for (uint256 i; i < specs.length; ++i) {
            out = string.concat(
                out,
                i == 0 ? "" : ",",
                '{"symbol":"',
                specs[i].symbol,
                '","address":"',
                vm.toString(address(tokens[i])),
                '","decimals":',
                vm.toString(specs[i].decimals),
                ',"kind":"',
                specs[i].kind,
                '","source":"',
                specs[i].source,
                '"}'
            );
        }
    }
}
