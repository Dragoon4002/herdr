import { links } from "@/lib/links";
import { Button, Logo, Reveal } from "./ui";

const cols = [
  { title: "Product", items: [{ label: "Herdr Invest", href: links.investGuide }, { label: "Herdr Desk", href: links.runDesk }] },
  { title: "Network", items: [{ label: "HashScan testnet", href: links.hashscan }, { label: "Hyperliquid", href: links.hyperliquid }] },
  { title: "Code", items: [{ label: "Docs", href: links.docs }, { label: "GitHub", href: links.github }] },
];

export default function Footer() {
  return (
    <footer className="relative overflow-hidden">
      <section className="px-6 py-24">
        <Reveal className="mx-auto flex max-w-6xl flex-col items-start justify-between gap-10 lg:flex-row lg:items-end">
          <h2 className="max-w-xl text-4xl leading-[1.08] text-foreground sm:text-[56px]">Stop asking for trust. Show the ledger.</h2>
          <div className="flex flex-col gap-3 sm:flex-row">
            <Button href={links.investGuide}>Open Herdr Invest</Button>
            <Button href={links.runDesk} variant="ghost">
              Run the desk
            </Button>
          </div>
        </Reveal>
      </section>
      <p aria-hidden className="pointer-events-none absolute inset-x-0 -bottom-[0.18em] -z-10 select-none text-center text-[28vw] font-light leading-none tracking-[-0.06em] text-white/[0.035]">
        Herdr
      </p>
      <div className="mx-auto grid max-w-6xl grid-cols-2 gap-10 border-t px-6 py-14 md:grid-cols-[2fr_1fr_1fr_1fr]">
        <div className="col-span-2 md:col-span-1">
          <Logo />
          <p className="mt-4 max-w-xs text-sm text-muted-foreground">An AI trading desk your investors can verify. Built on Hedera.</p>
        </div>
        {cols.map((c) => (
          <div key={c.title}>
            <p className="mb-4 font-mono text-xs uppercase tracking-[0.14em] text-muted-foreground">{c.title}</p>
            <ul className="space-y-2.5">
              {c.items.map((it) => (
                <li key={it.label}>
                  <a href={it.href} className="text-sm text-foreground/80 transition-colors hover:text-primary">
                    {it.label}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>
      <p className="mx-auto max-w-6xl px-6 pb-10 font-mono text-xs text-muted-foreground/60">Testnet software. Not investment advice.</p>
    </footer>
  );
}
