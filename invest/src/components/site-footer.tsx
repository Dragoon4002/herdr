import { deployments, hashscan } from "@/config/chain";

export function SiteFooter() {
  return (
    <footer className="mt-24 border-t bg-card">
      <div className="mx-auto flex max-w-6xl flex-col gap-3 px-4 py-8 text-sm text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <p>Herdr Invest runs on Hedera testnet. Test tokens only; nothing here is real money or investment advice.</p>
        <p className="flex gap-4">
          <a className="underline-offset-4 hover:text-foreground hover:underline" href={hashscan.contract(deployments.factory)} target="_blank" rel="noreferrer">Fund factory</a>
          <a className="underline-offset-4 hover:text-foreground hover:underline" href={hashscan.topic(deployments.pricesTopic)} target="_blank" rel="noreferrer">Price feed</a>
        </p>
      </div>
    </footer>
  );
}
