import { AssetPage } from "./asset-page";

const PRERENDERED = ["_", "HBAR", "SAUCE", "WBTC", "WETH", "HBARX", "PACK", "USDC", "USDT", "NVDA", "AAPL", "TSLA", "SPY", "QQQ", "MSFT", "AMZN", "META", "COIN"];

export const dynamicParams = false;

export function generateStaticParams() {
  return PRERENDERED.map((asset) => ({ asset }));
}

export default function Page() {
  return <AssetPage />;
}
