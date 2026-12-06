"use client";

import { Check, X } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";

const STEPS = [
  { title: "Claim test hUSDC", desc: "Take 10,000 hUSDC from the faucet once a day.", thumbnail: "/thumbnail1.png", hoverBg: "group-hover:bg-[#e2a9f1]" },
  { title: "Request a deposit", desc: "Your hUSDC waits in the vault until the next settlement.", thumbnail: "/thumbnail2.png", hoverBg: "group-hover:bg-[#f5c882]" },
  { title: "Settle at NAV", desc: "Pending deposits and redemptions clear at the current NAV. Anyone can trigger it.", thumbnail: "/thumbnail3.png", hoverBg: "group-hover:bg-[#a5b4fc]" },
  { title: "Watch the AI, leave anytime", desc: "Every decision and trade is on Hedera. Emergency exit hands you your share of every holding.", thumbnail: "/thumbnail4.png", hoverBg: "group-hover:bg-[#c4b5fd]" },
];

const RULES: { who: string; action: string; allowed: boolean }[] = [
  { who: "You", action: "Deposit hUSDC", allowed: true },
  { who: "You", action: "Redeem shares", allowed: true },
  { who: "You", action: "Emergency exit, in kind", allowed: true },
  { who: "AI", action: "Swap within the mandate", allowed: true },
  { who: "AI", action: "Trade above max trade size", allowed: false },
  { who: "AI", action: "Withdraw to any wallet", allowed: false },
  { who: "Manager", action: "Withdraw to any wallet", allowed: false },
];

const EASE = [0.25, 0.1, 0.25, 1] as const;

export function HowItWorks() {
  const reduce = useReducedMotion();
  return (
    <section aria-labelledby="how" className="px-4 pb-12 pt-24 sm:px-6">
      <div className="mx-auto max-w-6xl">
        <h2 id="how" className="mb-3 text-3xl font-semibold leading-tight tracking-tight text-white sm:text-[40px]">How Herdr Invest works.</h2>
        <p className="mb-14 max-w-lg text-sm leading-relaxed text-gray-400">Deposit into an AI-run vault, settle at NAV, and verify every move on Hedera.</p>
        <ol className="grid grid-cols-1 gap-5 sm:grid-cols-2">
          {STEPS.map((s, i) => (
            <motion.li
              key={s.title}
              initial={reduce ? false : { opacity: 0, y: 40 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true, margin: "-60px" }}
              transition={{ duration: 0.5, delay: i * 0.1, ease: EASE }}
              className="feature-card hover-lift group flex flex-col overflow-hidden rounded-[20px] border border-white/[0.06] bg-[#161616] transition-all hover:border-white/[0.1]"
            >
              <div className="relative aspect-[4/3] overflow-hidden bg-[#161616] p-5">
                <div className={`flex h-full w-full items-center justify-center overflow-hidden rounded-2xl border border-white/[0.08] bg-[#161616] transition-colors duration-300 ${s.hoverBg}`}>
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src={s.thumbnail} alt="" width={500} height={500} className="h-full object-contain transition-transform duration-300 group-hover:scale-[1.2]" />
                </div>
              </div>
              <div className="p-6 pb-7 pt-5">
                <h3 className="mb-2.5 text-lg font-semibold text-white"><span className="mr-2 text-gray-500">{i + 1}.</span>{s.title}</h3>
                <p className="text-sm leading-relaxed text-gray-400">{s.desc}</p>
              </div>
            </motion.li>
          ))}
        </ol>
      </div>
    </section>
  );
}

export function CtaBanner() {
  return (
    <section aria-labelledby="cta" className="px-4 py-24 sm:px-6">
      <div className="mx-auto flex max-w-6xl flex-col items-start justify-between gap-12 lg:flex-row">
        <div className="max-w-xl">
          <h2 id="cta" className="text-4xl font-semibold leading-[1.1] tracking-tight sm:text-5xl lg:text-[56px]">The AI can trade. It can never withdraw.</h2>
          <p className="mt-6 max-w-md text-base leading-relaxed text-gray-300">
            The vault contract has no function that moves money to the manager or the AI. Every rule below is enforced on-chain, not promised.
          </p>
        </div>
        <table className="w-full max-w-md overflow-hidden rounded-[20px] border border-white/[0.06] bg-[#161616] text-sm">
          <caption className="sr-only">Who can do what with fund money</caption>
          <thead>
            <tr className="border-b border-border bg-accent/30 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
              <th scope="col" className="px-5 py-3 font-medium">Who</th>
              <th scope="col" className="px-2 py-3 font-medium">Action</th>
              <th scope="col" className="px-5 py-3 text-right font-medium">Allowed</th>
            </tr>
          </thead>
          <tbody>
            {RULES.map((r) => (
              <tr key={`${r.who}-${r.action}`} className="border-b border-border last:border-0">
                <td className="px-5 py-3 text-muted-foreground">{r.who}</td>
                <td className={r.allowed ? "px-2 py-3 text-white" : "px-2 py-3 text-muted-foreground line-through decoration-bear/70"}>{r.action}</td>
                <td className="px-5 py-3">
                  {r.allowed ? <Check className="ml-auto size-4 text-bull" aria-label="Yes" /> : <X className="ml-auto size-4 text-bear" aria-label="Not possible" />}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
