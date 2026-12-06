import { erc20Abi, parseAbi } from "viem";

export { erc20Abi };

export const factoryAbi = parseAbi(["function funds() view returns (address[])"]);

export const vaultAbi = parseAbi([
  "function name() view returns (string)",
  "function symbol() view returns (string)",
  "function totalSupply() view returns (uint256)",
  "function balanceOf(address) view returns (uint256)",
  "function asset() view returns (address)",
  "function manager() view returns (address)",
  "function executor() view returns (address)",
  "function uaid() view returns (string)",
  "function decisionsTopic() view returns (string)",
  "function allowedAssets() view returns (address[])",
  "function tvlCap() view returns (uint256)",
  "function maxTradeBps() view returns (uint16)",
  "function paused() view returns (bool)",
  "function navUsd() view returns (uint256)",
  "function sharePriceUsd() view returns (uint256)",
  "function holdings() view returns (address[] tokens, uint256[] balances, uint256[] valuesUsd)",
  "function isInvestor(address account) view returns (bool)",
  "function pendingOf(address investor) view returns (uint256 depositUsdc, uint256 redeemShares)",
  "function pendingTotals() view returns (uint256 depositUsdc, uint256 redeemShares, uint256 investors)",
  "function requestDeposit(uint256 usdcAmount)",
  "function cancelDeposit()",
  "function requestRedeem(uint256 shares)",
  "function settle()",
  "function emergencyExit(uint256 shares)",
  "error StalePrice(address asset)",
  "error PriceJump(address asset, uint256 previous, uint256 next)",
  "error Slippage(uint256 out, uint256 minOut)",
  "error TvlCapExceeded()",
  "error NotInvestor()",
  "error IsPaused()",
  "error NothingPending()",
  "error ZeroAmount()",
  "error BelowMinimum()",
  "error InsufficientBalance()",
  "error ERC20InsufficientBalance(address sender, uint256 balance, uint256 needed)",
  "error ERC20InsufficientAllowance(address spender, uint256 allowance, uint256 needed)",
]);

export const faucetAbi = parseAbi([
  "function drip()",
  "function nextDripAt(address who) view returns (uint256)",
  "error TooSoon(uint256 nextAt)",
]);
