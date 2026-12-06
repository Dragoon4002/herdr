"use client";
import { motion } from "motion/react";
import { links } from "@/lib/links";
import { Button, TokenLogo } from "./ui";

const ease = [0.25, 0.1, 0.25, 1] as const;
const ticker = ["hNVDA", "hAAPL", "hTSLA", "hBTC", "hETH", "hSOL", "hHBAR", "hSP500"];

export default function Hero() {
  return (
    <section id="top" className="relative flex min-h-[92vh] items-center overflow-hidden">
      <motion.video
        autoPlay
        muted
        loop
        playsInline
        poster="/bgimg.jpg"
        initial={{ opacity: 0, scale: 1.05 }}
        animate={{ opacity: 0.45, scale: 1 }}
        transition={{ duration: 1.2, ease }}
        className="absolute inset-0 h-full w-full object-cover"
      >
        <source src="/bgvid.mp4" type="video/mp4" />
      </motion.video>
      <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,transparent_0%,#101010cc_70%)]" />
      <div className="absolute inset-x-0 bottom-0 h-[420px] bg-gradient-to-t from-background via-background/80 to-transparent" />
      <motion.div
        initial={{ opacity: 0, y: 30 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.8, delay: 0.3, ease }}
        className="relative z-10 mx-auto w-full max-w-6xl px-6 pt-24 text-center"
      >
        <p className="mb-6 inline-flex items-center gap-2 rounded-full border border-input bg-background/40 px-3 py-1 font-mono text-xs text-muted-foreground backdrop-blur">
          <span className="h-1.5 w-1.5 rounded-full bg-primary" aria-hidden />
          Live on Hedera testnet
        </p>
        <h1 className="mx-auto max-w-4xl text-[44px] leading-[1.02] text-foreground sm:text-7xl lg:text-[88px]">
          Run a fund your investors can verify
        </h1>
        <p className="mx-auto mt-6 max-w-2xl text-base leading-relaxed text-muted-foreground sm:text-lg">
          Herdr is an AI-powered trading desk for independent hedge fund managers. Investor money sits in a Hedera vault the AI can
          trade but never withdraw, and every decision is recorded on-chain.
        </p>
        <div className="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
          <Button href={links.invest}>Open Herdr Invest</Button>
          <Button href={links.github} variant="ghost" external>
            Run the desk
          </Button>
        </div>
        <p className="mt-14 flex flex-wrap items-center justify-center gap-x-4 gap-y-2 font-mono text-xs tracking-wide text-muted-foreground/70">
          {ticker.map((t) => (
            <span key={t} className="flex items-center gap-1.5"><TokenLogo symbol={t} size={14} />{t}</span>
          ))}
          <span className="text-muted-foreground/50">priced from Hyperliquid</span>
        </p>
      </motion.div>
    </section>
  );
}
