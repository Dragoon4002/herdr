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
import { useLiveTicks } from "@/hooks/use-live-ticks";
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
        <NetworkBadge className="mb-4 flex px-3" />
        <nav aria-label="Main">
          <NavList onNavigate={() => setOpen(false)} />
        </nav>
        <SignOutButton className="mt-4 h-9 justify-start rounded-lg px-3 text-muted-foreground" />
      </SheetContent>
    </Sheet>
  );
}

function NetworkBadge({ className }: { className?: string }) {
  return (
    <span
      data-testid="network-badge"
      title="Hedera testnet with a simulated market: prices follow Hyperliquid, fills are minted by the Herdr venue"
      className={cn("items-center gap-2 text-xs whitespace-nowrap text-muted-foreground", className)}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-positive" />
      Hedera testnet, simulated market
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
  useLiveTicks();

  return (
    <>
      <a href="#main" className="sr-only z-50 rounded-md bg-brass px-3 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3">
        Skip to content
      </a>
      <div className="min-h-dvh lg:grid lg:grid-cols-[13.5rem_minmax(0,1fr)]">
        <aside className="sticky top-0 hidden h-dvh flex-col border-r px-3 py-4 lg:flex">
          <Link href="/" className="mb-6 rounded-lg px-2" aria-label="Herdr home">
            <Logo />
          </Link>
          <nav aria-label="Main" className="flex-1">
            <NavList />
          </nav>
          <div className="space-y-3 border-t px-2 pt-4">
            <NetworkBadge className="flex" />
            <SignOutButton className="h-8 w-full justify-start rounded-lg px-2 text-muted-foreground" />
          </div>
        </aside>
        <div className="flex min-w-0 flex-col">
          <header className="sticky top-0 z-30 border-b bg-background/85 backdrop-blur-xl">
            <div className="flex h-14 items-center gap-2 px-3 sm:px-6">
              <MobileNav />
              <Link href="/" className="rounded-lg lg:hidden" aria-label="Herdr home">
                <Logo />
              </Link>
              <div className="ml-auto flex items-center gap-1.5 sm:gap-2.5">
                <ModeBadge mode={mode.data?.current} />
                <EventFeed unread={live.unread} status={live.status} onOpen={live.markRead} />
                <KillSwitch />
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
            className="mx-auto w-full max-w-[90rem] flex-1 px-4 py-6 sm:px-6 lg:px-8"
          >
            <WalletGate>{children}</WalletGate>
          </motion.main>
        </div>
      </div>
    </>
  );
}
