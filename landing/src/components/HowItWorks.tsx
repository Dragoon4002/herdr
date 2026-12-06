import { ArrowRight, LockKeyhole, ScrollText, DoorOpen } from "lucide-react";
import { Reveal, SectionHead } from "./ui";

const steps = [
  { n: "01", app: "Herdr Desk", title: "The manager runs the desk", desc: "A self-hosted bench where an AI committee proposes trades, Kronos forecasts price, a risk gate checks every order, and the manager approves or hits the kill switch." },
  { n: "02", app: "FundVault", title: "The vault holds the money", desc: "Investor hUSDC sits in a Hedera smart contract. The AI executor can swap between allowed assets, capped per trade. It has no function to send funds out." },
  { n: "03", app: "Herdr Invest", title: "Investors watch and decide", desc: "Browse funds, read every AI decision live from HCS, deposit, redeem at NAV, or take an emergency exit in kind." },
];

const guarantees = [
  { icon: LockKeyhole, title: "AI can trade, never withdraw", desc: "Trades settle back into the vault. No withdraw path exists for the executor." },
  { icon: ScrollText, title: "Every decision on Hedera", desc: "Reasoning, debate and risk verdict are posted to an HCS topic before the trade." },
  { icon: DoorOpen, title: "Exit anytime", desc: "Emergency exit pays your pro-rata slice of every holding, even when paused." },
];

export default function HowItWorks() {
  return (
    <section id="how" className="scroll-mt-20 px-6 py-24">
      <div className="mx-auto max-w-6xl">
        <SectionHead eyebrow="How it works" title="Manager desk, vault, investors." sub="Two apps and one contract. The manager decides, the vault enforces, investors verify." />
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {steps.map((s, i) => (
            <Reveal key={s.n} delay={i * 0.08} className="relative">
              <div className="hover-lift flex h-full flex-col rounded-2xl border bg-card/60 p-7 hover:border-white/10">
                <div className="flex items-center justify-between font-mono text-xs text-muted-foreground">
                  <span>{s.n}</span>
                  <span className="rounded-full border border-input px-2.5 py-0.5 text-foreground/80">{s.app}</span>
                </div>
                <h3 className="mt-10 text-xl text-foreground">{s.title}</h3>
                <p className="mt-3 text-sm leading-relaxed text-muted-foreground">{s.desc}</p>
              </div>
              {i < 2 && <ArrowRight className="absolute -right-3.5 top-1/2 z-10 hidden h-5 w-5 -translate-y-1/2 text-primary md:block" aria-hidden />}
            </Reveal>
          ))}
        </div>
        <Reveal className="mt-4 grid grid-cols-1 gap-px overflow-hidden rounded-2xl border bg-border md:grid-cols-3">
          {guarantees.map((g) => (
            <div key={g.title} className="bg-background p-7">
              <g.icon className="h-5 w-5 text-primary" strokeWidth={1.5} aria-hidden />
              <h3 className="mt-5 text-lg text-foreground">{g.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{g.desc}</p>
            </div>
          ))}
        </Reveal>
      </div>
    </section>
  );
}
