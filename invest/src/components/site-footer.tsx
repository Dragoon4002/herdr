"use client";

import { usePathname } from "next/navigation";
import { Plus } from "lucide-react";
import { deployments, hashscan } from "@/config/chain";

const FAQ = [
  { q: "Can the AI or the manager take my money?", a: "No. The vault contract has no function that sends assets to the manager or the AI. The AI's executor key can only swap between the fund's allowed assets, within the max trade size." },
  { q: "When do I get my shares?", a: "Deposits are queued and turned into shares at the next settlement, at the NAV of that moment. Anyone can trigger a settlement with Settle now once oracle prices are fresh." },
  { q: "Why is Settle now disabled?", a: "Oracle prices are posted right before the desk trades or settles. If they are older than 30 minutes, settle() would revert, so the button waits for the desk's next hourly settlement. Your request stays queued." },
  { q: "How does emergency exit work?", a: "It burns your shares and sends you your pro-rata slice of every token the vault holds. It needs no prices and works even while the fund is paused." },
  { q: "Where can I verify the AI's decisions?", a: "Every verdict, trade and settlement is posted to the fund's Hedera Consensus Service topic. Each entry on the fund page links to HashScan." },
];

function Faq() {
  return (
    <div className="mx-auto w-full max-w-xl px-4 py-10">
      <h2 className="mb-4 text-2xl font-normal tracking-tight text-foreground">FAQs</h2>
      {FAQ.map((item) => (
        <details key={item.q} className="group border-b border-border">
          <summary className="flex cursor-pointer list-none items-center justify-between py-4 text-left text-sm text-foreground [&::-webkit-details-marker]:hidden">
            {item.q}
            <Plus className="ml-4 size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-45" aria-hidden="true" />
          </summary>
          <p className="pb-4 text-sm leading-relaxed text-muted-foreground">{item.a}</p>
        </details>
      ))}
    </div>
  );
}

function Links() {
  return (
    <div className="mx-auto flex max-w-[1400px] flex-col gap-3 px-4 pt-10 text-sm text-muted-foreground sm:flex-row sm:items-center sm:justify-between md:px-6">
      <p>Herdr Invest runs on Hedera testnet. Test tokens only, not investment advice.</p>
      <p className="flex gap-5">
        <a className="hover:text-foreground" href={hashscan.contract(deployments.factory)} target="_blank" rel="noreferrer">Fund factory</a>
        <a className="hover:text-foreground" href={hashscan.contract(deployments.faucet)} target="_blank" rel="noreferrer">Faucet</a>
        {deployments.pricesTopic && <a className="hover:text-foreground" href={hashscan.topic(deployments.pricesTopic)} target="_blank" rel="noreferrer">Price feed</a>}
      </p>
    </div>
  );
}

// Landing gets the Ghost wordmark footer; app pages get the Ghost client FAQ footer.
export function SiteFooter() {
  const landing = usePathname() === "/";
  return (
    <footer className="relative mt-16 overflow-hidden">
      {!landing && <Faq />}
      <Links />
      {landing ? (
        <p aria-hidden="true" className="pointer-events-none mt-6 select-none text-center text-[30vw] font-light leading-[0.78] tracking-[-0.06em] text-foreground opacity-[0.06] [margin-bottom:-6vw] lg:text-[23rem]">
          HERDR
        </p>
      ) : (
        <div className="h-10" />
      )}
    </footer>
  );
}
