"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { motion } from "motion/react";
import { cn } from "@/lib/utils";
import { WalletButton, NetworkBanner } from "./wallet-button";

const NAV = [
  { href: "/", label: "Funds" },
  { href: "/faucet", label: "Faucet" },
];

export function Logo() {
  return (
    <span className="flex items-center gap-2">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/logo-mark.png" alt="" width={32} height={32} className="size-8" />
      <span className="hidden font-display text-[1.6rem] leading-none tracking-wide text-[#efeafd] sm:inline">HERDR</span>
    </span>
  );
}

function isActive(href: string, pathname: string) {
  return href === "/" ? pathname === "/" || pathname.startsWith("/fund") : pathname.startsWith(href);
}

export function SiteHeader() {
  const pathname = usePathname();
  const overlay = pathname === "/";
  return (
    <header className={cn("z-50 w-full", overlay ? "fixed inset-x-0 top-0 bg-transparent backdrop-blur-md" : "sticky top-0 bg-[#101010]/85 backdrop-blur-md")}>
      <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-3 px-4 sm:px-6">
        <div className="flex items-center gap-1">
          <Link href="/" aria-label="Herdr Invest home" className="mr-2 rounded-full sm:mr-4">
            <Logo />
          </Link>
          <nav aria-label="Main" className="flex items-center gap-0.5">
            {NAV.map((item) => {
              const active = isActive(item.href, pathname);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={cn("relative rounded-full px-3 py-1.5 text-sm font-medium transition-colors sm:px-4", active ? "text-background" : "text-muted-foreground hover:text-foreground")}
                >
                  {active && <motion.span layoutId="nav-pill" className="absolute inset-0 rounded-full bg-foreground" transition={{ type: "spring", stiffness: 400, damping: 30 }} />}
                  <span className="relative z-10">{item.label}</span>
                </Link>
              );
            })}
          </nav>
        </div>
        <WalletButton />
      </div>
      <NetworkBanner />
    </header>
  );
}
