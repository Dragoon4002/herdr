import { links } from "@/lib/links";
import { Reveal, SectionHead, TokenLogo } from "./ui";

const pillars = [
  { tag: "HCS", title: "Decision log", desc: "Each fund has its own Hedera Consensus Service topic. Every proposal, debate and verdict is timestamped and ordered by consensus." },
  { tag: "HCS-14", title: "Agent identity", desc: "The fund's AI gets a universal agent ID, stored on the vault, so investors know exactly which agent is trading." },
  { tag: "EVM", title: "Vault contracts", desc: "FundVault, PriceOracle and HerdrVenue on Hedera's EVM. Per-trade caps, allowed assets, pause and emergency exit." },
  { tag: "Testnet", title: "Live today", desc: "Running on Hedera testnet (chain 296). Every transaction is public on HashScan." },
];

const assets = ["hUSDC", "hHBAR", "hBTC", "hETH", "hSOL", "hNVDA", "hAAPL", "hTSLA", "hMSFT", "hGOOGL", "hAMZN", "hSP500", "hNDX"];

export default function Hedera() {
  return (
    <section id="hedera" className="scroll-mt-20 px-6 py-24">
      <div className="mx-auto max-w-6xl">
        <SectionHead eyebrow="Built on Hedera" title="Proof lives on a public ledger, not in a pitch deck." />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          {pillars.map((p, i) => (
            <Reveal key={p.tag} delay={i * 0.06}>
              <div className="hover-lift h-full rounded-2xl border bg-card/60 p-7 hover:border-white/10">
                <span className="font-mono text-xs text-primary">{p.tag}</span>
                <h3 className="mt-6 text-xl text-foreground">{p.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{p.desc}</p>
              </div>
            </Reveal>
          ))}
        </div>
        <Reveal className="mt-14">
          <p className="mb-5 text-sm text-muted-foreground">
            Tokenized stocks, indices and crypto, priced from{" "}
            <a href={links.hyperliquid} target="_blank" rel="noopener noreferrer" className="text-foreground underline decoration-white/20 underline-offset-4 hover:decoration-primary">
              Hyperliquid
            </a>
            .
          </p>
          <div className="relative overflow-hidden [mask-image:linear-gradient(to_right,transparent,black_10%,black_90%,transparent)]">
            <div className="animate-marquee flex w-max gap-3">
              {[...assets, ...assets].map((a, i) => (
                <span key={`${a}-${i}`} className="flex shrink-0 items-center gap-2 rounded-full border border-input py-2 pl-2 pr-4 font-mono text-sm text-foreground/80">
                  <TokenLogo symbol={a} />
                  {a}
                </span>
              ))}
            </div>
          </div>
        </Reveal>
      </div>
    </section>
  );
}
