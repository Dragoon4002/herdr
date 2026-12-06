"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { Menu, PauseCircle } from "lucide-react";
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
import { Logo, NavList } from "./nav";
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
      <div className="flex min-h-dvh">
        <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col border-r bg-card/40 p-4 lg:flex">
          <Link href="/" className="mb-7 rounded-md px-2 py-1" aria-label="Herdr home">
            <Logo />
          </Link>
          <nav aria-label="Main" className="flex-1">
            <NavList />
          </nav>
          <SignOutButton className="h-9 justify-start px-3 text-muted-foreground" />
        </aside>
        <div className="flex min-w-0 flex-1 flex-col">
          <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b bg-background/85 px-3 backdrop-blur sm:px-6">
            <MobileNav />
            <Link href="/" className="lg:hidden" aria-label="Herdr home">
              <Logo className="[&>span]:text-lg" />
            </Link>
            <div className="ml-auto flex items-center gap-1.5 sm:gap-2.5">
              <NetworkBadge className="hidden md:inline-flex" />
              <ModeBadge mode={mode.data?.current} />
              <EventFeed unread={live.unread} status={live.status} onOpen={live.markRead} />
              <KillSwitch />
            </div>
          </header>
          {mode.data?.paused && <PausedBanner />}
          <motion.main
            id="main"
            key={pathname}
            variants={page}
            initial="initial"
            animate="enter"
            className="contour mx-auto w-full max-w-[1400px] flex-1 px-4 py-6 sm:px-6 lg:px-8 lg:py-8"
          >
            <WalletGate>{children}</WalletGate>
          </motion.main>
        </div>
      </div>
    </>
  );
}
