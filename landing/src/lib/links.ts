const docs = process.env.NEXT_PUBLIC_DOCS_URL ?? "http://localhost:3109";

export const links = {
  docs,
  // Desk and portal are self-hosted per fund, so the landing CTAs open their guides.
  runDesk: `${docs}/run-the-desk`,
  investGuide: `${docs}/herdr-invest`,
  github: "https://github.com/snehendu098/herdr",
  hashscan: "https://hashscan.io/testnet",
  hyperliquid: "https://hyperliquid.xyz",
};
