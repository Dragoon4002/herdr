"use client";
import { useState } from "react";
import { Menu, X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { links } from "@/lib/links";
import { Logo } from "./ui";

const nav = [
  { label: "How it works", href: "#how" },
  { label: "Committee", href: "#committee" },
  { label: "Hedera", href: "#hedera" },
  { label: "FAQ", href: "#faq" },
  { label: "Docs", href: links.docs },
];

export default function Navbar() {
  const [open, setOpen] = useState(false);
  return (
    <nav className="fixed inset-x-0 top-0 z-50 border-b border-white/[0.04] bg-background/60 backdrop-blur-md">
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-6">
        <Logo />
        <div className="hidden items-center gap-1 md:flex">
          {nav.map((n) => (
            <a key={n.href} href={n.href} className="rounded-full px-4 py-2 text-sm text-muted-foreground transition-colors hover:bg-white/[0.06] hover:text-foreground">
              {n.label}
            </a>
          ))}
        </div>
        <a href={links.investGuide} className="hidden rounded-full bg-primary px-5 py-2 text-sm text-primary-foreground transition-opacity hover:opacity-90 md:block">
          Open Herdr Invest
        </a>
        <button onClick={() => setOpen(!open)} aria-label={open ? "Close menu" : "Open menu"} aria-expanded={open} className="p-2 text-muted-foreground md:hidden">
          {open ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </button>
      </div>
      <AnimatePresence>
        {open && (
          <motion.div initial={{ height: 0, opacity: 0 }} animate={{ height: "auto", opacity: 1 }} exit={{ height: 0, opacity: 0 }} className="overflow-hidden border-t border-white/[0.06] bg-card md:hidden">
            <div className="space-y-1 p-6">
              {nav.map((n) => (
                <a key={n.href} href={n.href} onClick={() => setOpen(false)} className="block py-2 text-sm text-muted-foreground">
                  {n.label}
                </a>
              ))}
              <a href={links.investGuide} className="mt-4 block rounded-full bg-primary px-5 py-2.5 text-center text-sm text-primary-foreground">
                Open Herdr Invest
              </a>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </nav>
  );
}
