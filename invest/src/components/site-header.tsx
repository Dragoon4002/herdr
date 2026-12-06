"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { cn } from "@/lib/utils";
import { WalletButton, NetworkBanner } from "./wallet-button";

const NAV = [
  { href: "/", label: "Funds" },
  { href: "/faucet", label: "Faucet" },
];
// placeholder until the landing app ships /about
const LEARN_MORE = "https://herdr.xyz";

export function Logo() {
  return (
    <span className="flex items-center gap-2 text-2xl font-normal tracking-tight">
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/logo-mark.png" alt="" width={26} height={26} className="size-[26px]" />
      <span className="hidden sm:inline">Herdr</span>
    </span>
  );
}

function isActive(href: string, pathname: string) {
  return href === "/" ? pathname === "/" || pathname.startsWith("/fund") : pathname.startsWith(href);
}

function useScrolled() {
  const [scrolled, setScrolled] = useState(false);
  useEffect(() => {
    const on = () => setScrolled(window.scrollY > 4);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);
  return scrolled;
}

// transparent at the top, solid with a hairline once scrolled (nearly navbar)
export function SiteHeader() {
  const pathname = usePathname();
  const scrolled = useScrolled();
  return (
    <header className={cn("sticky top-0 z-40 w-full border-b transition-colors duration-200", scrolled ? "border-border bg-background/55 backdrop-blur-xl backdrop-saturate-150" : "border-transparent bg-transparent")}>
      <div className="mx-auto flex h-16 max-w-[1400px] items-center justify-between gap-4 px-4 md:px-6">
        <Link href="/" aria-label="Herdr Invest home" className="rounded-full">
          <Logo />
        </Link>
        <div className="flex items-center gap-2 sm:gap-6">
          <nav aria-label="Main" className="flex items-center gap-1 sm:gap-4">
            {NAV.map((item) => {
              const active = isActive(item.href, pathname);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={cn("inline-flex h-10 items-center px-2 text-[15px] transition-colors duration-150", active ? "text-foreground" : "text-muted-foreground hover:text-foreground")}
                >
                  {item.label}
                </Link>
              );
            })}
            <a href={LEARN_MORE} target="_blank" rel="noreferrer" className="hidden h-10 items-center px-2 text-[15px] text-muted-foreground transition-colors duration-150 hover:text-foreground sm:inline-flex">
              Learn more
            </a>
          </nav>
          <WalletButton />
        </div>
      </div>
      <NetworkBanner />
    </header>
  );
}
