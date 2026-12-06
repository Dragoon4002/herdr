"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { cn } from "@/lib/utils";
import { WalletButton, NetworkBanner } from "./wallet-button";

const NAV = [
  { href: "/", label: "Funds" },
  { href: "/faucet", label: "Faucet" },
];

export function Logo() {
  return (
    <span className="flex items-center gap-2.5">
      <svg width="28" height="28" viewBox="0 0 28 28" aria-hidden="true">
        <rect width="28" height="28" rx="8" fill="var(--brass)" />
        <path d="M7 20V8M7 14h7m0-6v12M18 20c0-4 1.5-6 4-6" stroke="var(--pine-950)" strokeWidth="2.4" strokeLinecap="round" fill="none" />
      </svg>
      <span className="font-heading text-[1.15rem] font-semibold tracking-tight">
        Herdr <span className="font-normal text-lichen">Invest</span>
      </span>
    </span>
  );
}

export function SiteHeader() {
  const pathname = usePathname();
  return (
    <header className="sticky top-0 z-30 bg-pine text-bone">
      <div className="mx-auto flex h-16 max-w-6xl items-center gap-3 px-4 sm:gap-6 sm:px-6">
        <Link href="/" aria-label="Herdr Invest home" className="rounded-md">
          <Logo />
        </Link>
        <nav aria-label="Main" className="flex items-center gap-1">
          {NAV.map((item) => {
            const active = item.href === "/" ? pathname === "/" || pathname.startsWith("/fund") : pathname.startsWith(item.href.replace(/\/$/, ""));
            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "rounded-md px-2.5 py-1.5 text-sm text-lichen transition-colors hover:text-bone",
                  active && "bg-pine-800 text-bone",
                )}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>
        <div className="ml-auto">
          <WalletButton />
        </div>
      </div>
      <NetworkBanner />
    </header>
  );
}
