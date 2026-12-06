"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { Menu, PauseCircle, Plus } from "lucide-react";
import { motion } from "motion/react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useRef, useState, type ReactNode } from "react";
import { FULL, killSequence } from "@/components/motion/timelines";
import { page } from "@/components/motion/variants";
import { ModeBadge } from "@/components/herd/signals";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { useLiveEvents } from "@/hooks/use-live-events";
import { useMode } from "@/lib/api/queries";
import { cn } from "@/lib/utils";
import { EventFeed } from "./event-feed";
import { KillSwitch } from "./kill-switch";
import { Logo, NavList, TopNav } from "./nav";
import { SignOutButton } from "./sign-out";
import { WalletGate } from "./wallet-gate";

function MobileNav() {
  const [open, setOpen] = useState(false);
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" className="size-9 lg:hidden" aria-label="Open navigation">
          <Menu aria-hidden className="size-5" />
        </Button>
      </SheetTrigger>
      <SheetContent side="left" className="w-72 p-4">
        <SheetTitle className="mb-4">
          <Logo />
        </SheetTitle>
        <NetworkBadge className="mb-4 inline-flex self-start" />
        <nav aria-label="Main">
          <NavList onNavigate={() => setOpen(false)} />
        </nav>
        <SignOutButton className="mt-4 h-10 justify-start rounded-full px-4 text-muted-foreground" />
      </SheetContent>
    </Sheet>
  );
}

function NetworkBadge({ className }: { className?: string }) {
  return (
    <span
      data-testid="network-badge"
      title="Hedera testnet with a simulated market: prices follow Hyperliquid, fills are minted by the Herdr venue"
      className={cn("h-7 items-center gap-1.5 rounded-full bg-sky/10 px-2.5 text-xs whitespace-nowrap text-sky", className)}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-sky" />
      Hedera testnet · simulated market
    </span>
  );
}

const FAQ = [
  ["What is Herdr?", "An AI-powered trading desk for independent fund managers. Investors deposit hUSDC into a vault on Hedera; a committee of AI agents trades h-tokens inside it."],
  ["Can the AI or the manager withdraw investor money?", "No. The vault lets the executor trade between allowed assets only, and no function moves assets out to the manager or the AI. Investors can always exit in kind."],
  ["Where is every decision recorded?", "Each committee verdict, trade and settlement is written to the fund’s Hedera Consensus Service topic, so anyone can verify it on HashScan."],
  ["Is this real money?", "Not yet. Herdr runs on Hedera testnet with a simulated market: prices follow Hyperliquid and fills are minted by the Herdr venue."],
];

function Footer() {
  return (
    <footer className="mx-auto w-full max-w-xl px-4 py-10">
      <h2 className="mb-4 text-lg font-semibold">FAQs</h2>
      {FAQ.map(([q, a]) => (
        <details key={q} className="group border-b">
          <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 text-sm font-medium [&::-webkit-details-marker]:hidden">
            {q}
            <Plus aria-hidden className="size-4 shrink-0 text-indigo-500 transition-transform group-open:rotate-45" />
          </summary>
          <p className="pb-4 text-sm leading-relaxed text-muted-foreground">{a}</p>
        </details>
      ))}
      <NetworkBadge className="mt-8 inline-flex" />
    </footer>
  );
}

function PausedBanner() {
  const ref = useRef<HTMLDivElement>(null);
  useGSAP(() => {
    const mm = gsap.matchMedia();
    mm.add(FULL, () => {
      if (ref.current) killSequence(ref.current);
    });
    return () => mm.revert();
  });
  return (
    <div ref={ref} role="status" className="flex items-center gap-2 border-b border-bear/40 bg-bear/10 px-4 py-2 text-sm text-bear sm:px-6">
      <PauseCircle data-kill="icon" aria-hidden className="size-4 shrink-0" />
      <span data-kill="text">Trading is paused. Open orders were cancelled and nothing executes until you resume.</span>
    </div>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const mode = useMode();
  const live = useLiveEvents();

  return (
    <>
      <a href="#main" className="sr-only z-50 rounded-md bg-brass px-3 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3">
        Skip to content
      </a>
      <div className="flex min-h-dvh flex-col">
        <header className="sticky top-0 z-30 w-full bg-background/80 backdrop-blur-xl">
          <div className="flex h-16 items-center gap-2 px-3 sm:px-6 lg:px-10">
            <MobileNav />
            <Link href="/" className="mr-2 rounded-full lg:mr-4" aria-label="Herdr home">
              <Logo className="max-sm:[&>span]:text-lg" />
            </Link>
            <nav aria-label="Main" className="hidden lg:block">
              <TopNav />
            </nav>
            <div className="ml-auto flex items-center gap-1.5 sm:gap-2.5">
              <NetworkBadge className="hidden min-[1360px]:inline-flex" />
              <ModeBadge mode={mode.data?.current} />
              <EventFeed unread={live.unread} status={live.status} onOpen={live.markRead} />
              <KillSwitch />
              <SignOutButton className="hidden h-9 rounded-full px-3 text-muted-foreground lg:inline-flex" />
            </div>
          </div>
        </header>
        {mode.data?.paused && <PausedBanner />}
        <motion.main
          id="main"
          key={pathname}
          variants={page}
          initial="initial"
          animate="enter"
          className="mx-auto w-full max-w-6xl flex-1 px-4 py-6 sm:px-6 lg:py-10"
        >
          <WalletGate>{children}</WalletGate>
        </motion.main>
        <Footer />
      </div>
    </>
  );
}
