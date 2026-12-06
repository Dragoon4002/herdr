"use client";
import { motion } from "motion/react";
import { ArrowUpRight } from "lucide-react";

const ease = [0.25, 0.1, 0.25, 1] as const;

export function Reveal({ children, delay = 0, className }: { children: React.ReactNode; delay?: number; className?: string }) {
  return (
    <motion.div
      initial={{ opacity: 0, y: 30 }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, margin: "-60px" }}
      transition={{ duration: 0.6, delay, ease }}
      className={className}
    >
      {children}
    </motion.div>
  );
}

export function Logo() {
  return (
    <a href="#top" className="flex items-center gap-2.5" aria-label="Herdr home">
      <img src="/mark.png" alt="" width={32} height={32} className="h-8 w-8" />
      <span className="text-xl font-normal tracking-[-0.04em] text-foreground">Herdr</span>
    </a>
  );
}

export function SectionHead({ eyebrow, title, sub }: { eyebrow: string; title: string; sub?: string }) {
  return (
    <Reveal className="mb-12 max-w-2xl">
      <p className="mb-4 font-mono text-xs uppercase tracking-[0.14em] text-primary">{eyebrow}</p>
      <h2 className="text-3xl leading-[1.1] text-foreground sm:text-[44px]">{title}</h2>
      {sub && <p className="mt-4 text-base leading-relaxed text-muted-foreground">{sub}</p>}
    </Reveal>
  );
}

type BtnProps = { href: string; children: React.ReactNode; variant?: "primary" | "ghost"; external?: boolean };

export function Button({ href, children, variant = "primary", external }: BtnProps) {
  const look =
    variant === "primary"
      ? "bg-primary text-primary-foreground hover:opacity-90"
      : "border border-input text-foreground hover:bg-white/[0.04]";
  return (
    <a
      href={href}
      {...(external && { target: "_blank", rel: "noopener noreferrer" })}
      className={`inline-flex items-center gap-2 rounded-full px-6 py-3 text-sm font-normal transition-all focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${look}`}
    >
      {children}
      <ArrowUpRight className="h-4 w-4" aria-hidden />
    </a>
  );
}
