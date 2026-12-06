import { Plus } from "lucide-react";
import { SectionHead } from "./ui";

const faqs = [
  { q: "Can the AI or the manager run off with investor money?", a: "No. The executor can only call trade(), which swaps between allowed assets and always returns the output to the vault. There is no withdraw function for it, and each trade is capped at a share of NAV." },
  { q: "How do I check what the AI did?", a: "Each fund publishes to its own HCS topic: analyst reports, the bull and bear debate, the risk verdict and the final order. Herdr Invest streams it live, and anyone can read it from the Hedera mirror node or HashScan." },
  { q: "How do deposits and redemptions work?", a: "You request a deposit or redemption, then anyone can call settle(), which mints or burns shares at the current NAV using fresh oracle prices." },
  { q: "What if the manager pauses the fund?", a: "Emergency exit still works. It hands you your pro-rata slice of every holding, in kind, without waiting for anyone." },
  { q: "What can a fund trade?", a: "Tokenized US stocks (hNVDA, hAAPL, hTSLA…), indices (hSP500, hNDX) and crypto (hBTC, hETH, hSOL, hHBAR), priced from Hyperliquid." },
  { q: "Is this real money?", a: "Not yet. Herdr runs on Hedera testnet with test tokens so you can try every flow end to end." },
  { q: "How do I run my own desk?", a: "Herdr Desk is self-hosted. Clone the repo, add your keys, and deploy your own vault. Your models and strategy stay on your machine." },
];

export default function Faq() {
  return (
    <section id="faq" className="scroll-mt-20 px-6 py-24">
      <div className="mx-auto grid max-w-6xl grid-cols-1 gap-10 lg:grid-cols-[1fr_1.4fr]">
        <SectionHead eyebrow="FAQ" title="Questions investors ask." />
        <div className="divide-y border-y">
          {faqs.map((f) => (
            <details key={f.q} className="group py-5">
              <summary className="flex cursor-pointer list-none items-center justify-between gap-6 text-base text-foreground [&::-webkit-details-marker]:hidden">
                {f.q}
                <Plus className="h-4 w-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-45" aria-hidden />
              </summary>
              <p className="mt-3 max-w-xl text-sm leading-relaxed text-muted-foreground">{f.a}</p>
            </details>
          ))}
        </div>
      </div>
    </section>
  );
}
