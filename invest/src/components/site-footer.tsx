import { deployments, hashscan } from "@/config/chain";

export function SiteFooter() {
  return (
    <footer className="relative mt-24 overflow-hidden">
      <div className="mx-auto flex max-w-6xl flex-col gap-3 px-4 pt-10 text-sm text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <p>Herdr Invest runs on Hedera testnet. Test tokens only, not investment advice.</p>
        <p className="flex gap-5">
          <a className="hover:text-foreground" href={hashscan.contract(deployments.factory)} target="_blank" rel="noreferrer">Fund factory</a>
          {deployments.pricesTopic && <a className="hover:text-foreground" href={hashscan.topic(deployments.pricesTopic)} target="_blank" rel="noreferrer">Price feed</a>}
        </p>
      </div>
      <p aria-hidden="true" className="pointer-events-none mt-6 select-none text-center font-display text-[30vw] leading-[0.78] text-[#f7e9f9] opacity-30 [margin-bottom:-6vw] lg:text-[23rem]">
        HERDR
      </p>
    </footer>
  );
}
