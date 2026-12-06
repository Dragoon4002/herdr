import Link from "next/link";
import { DoorOpen, Lock, ScrollText } from "lucide-react";

const GUARANTEES = [
  { icon: Lock, title: "AI can trade, never withdraw" },
  { icon: ScrollText, title: "Every decision on Hedera" },
  { icon: DoorOpen, title: "Exit anytime" },
];

export function Hero() {
  return (
    <section className="px-4 pb-16 pt-20 text-center md:px-6 md:pb-24 md:pt-28">
      <h1 className="mx-auto max-w-3xl text-[40px] font-light leading-[1.08] tracking-[-0.035em] md:text-[60px]">Invest in AI-run funds you can verify</h1>
      <p className="mx-auto mt-6 max-w-lg text-pretty leading-7 text-muted-foreground">
        Each fund is a Hedera vault traded by an AI committee. You keep the exit; the AI only holds a trading key.
      </p>
      <ul className="mt-8 flex flex-wrap justify-center gap-2">
        {GUARANTEES.map(({ icon: Icon, title }) => (
          <li key={title} className="inline-flex items-center gap-2 rounded-full bg-secondary/60 px-3 py-1.5 text-[13px] text-muted-foreground">
            <Icon className="size-3.5 text-primary" aria-hidden="true" />
            {title}
          </li>
        ))}
      </ul>
      <div className="mt-10 flex flex-wrap items-center justify-center gap-3">
        <a href="#funds" className="inline-flex items-center rounded-full bg-primary px-6 py-3 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90">
          Explore funds
        </a>
        <Link href="/faucet" className="inline-flex items-center rounded-full border border-border bg-secondary/40 px-6 py-3 text-sm transition-colors hover:bg-secondary">
          Get test hUSDC
        </Link>
      </div>
    </section>
  );
}
