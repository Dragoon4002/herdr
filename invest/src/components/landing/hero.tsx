"use client";

import Link from "next/link";
import { DoorOpen, Lock, ScrollText } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { ShimmerButton } from "@/components/ui/shimmer-button";

const GUARANTEES = [
  { icon: Lock, title: "AI can trade, never withdraw" },
  { icon: ScrollText, title: "Every decision on Hedera" },
  { icon: DoorOpen, title: "Exit anytime" },
];

const EASE = [0.25, 0.1, 0.25, 1] as const;

export function Hero() {
  const reduce = useReducedMotion();
  const rise = (delay: number, y = 30) => (reduce ? {} : { initial: { opacity: 0, y }, animate: { opacity: 1, y: 0 }, transition: { duration: 0.8, delay, ease: EASE } });
  return (
    <section className="relative min-h-[88vh] overflow-hidden bg-[#101010]">
      <motion.img
        src="/hero-bg.jpg"
        alt=""
        initial={reduce ? { opacity: 0.4 } : { opacity: 0, y: 40, scale: 1.05 }}
        animate={{ opacity: 0.4, y: 0, scale: 1 }}
        transition={{ duration: 1.2, ease: EASE }}
        width={2400} height={1589} className="absolute inset-0 h-full w-full object-cover"
      />
      <div className="absolute inset-x-0 bottom-0 z-[1] h-[500px]" style={{ background: "linear-gradient(to top, #101010 0%, #101010e6 20%, #10101099 50%, #10101033 75%, transparent 100%)" }} />
      <div className="relative z-[2] flex min-h-[88vh] flex-col items-center justify-center px-6 pb-16 pt-28 text-center">
        <motion.h1 {...rise(0.3)} className="max-w-3xl text-[2.6rem] font-semibold leading-[1.05] tracking-tight text-white sm:text-6xl lg:text-7xl">
          Invest in AI-run funds you can verify
        </motion.h1>
        <motion.p {...rise(0.45, 20)} className="mt-6 max-w-xl text-base leading-relaxed text-gray-300 sm:text-lg">
          Each fund is a Hedera vault traded by an AI committee. You keep the exit; the AI only holds a trading key.
        </motion.p>
        <motion.ul {...rise(0.6, 20)} className="mt-10 flex flex-wrap justify-center gap-3">
          {GUARANTEES.map(({ icon: Icon, title }) => (
            <li key={title} className="glass-card flex items-center gap-2.5 rounded-full px-4 py-2.5 text-sm font-medium text-white">
              <Icon className="size-4 text-pink" aria-hidden="true" />
              {title}
            </li>
          ))}
        </motion.ul>
        <motion.div {...rise(0.75, 20)} className="mt-10 flex flex-wrap items-center justify-center gap-3">
          <ShimmerButton
            onClick={() => document.getElementById("funds")?.scrollIntoView({ behavior: reduce ? "auto" : "smooth" })}
            className="px-7 py-3.5 text-sm font-semibold"
            background="rgba(22,22,22,1)"
            shimmerColor="#e2a9f1"
          >
            Explore funds
          </ShimmerButton>
          <Link href="/faucet" className="rounded-full bg-[#e2a9f1] px-7 py-3.5 text-sm font-semibold text-gray-900 transition-opacity hover:opacity-90">
            Get test hUSDC
          </Link>
        </motion.div>
      </div>
    </section>
  );
}
