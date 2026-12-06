"use client";

import { useGSAP } from "@gsap/react";
import { gsap } from "gsap";
import { PauseCircle } from "lucide-react";
import { motion } from "motion/react";
import { usePathname } from "next/navigation";
import { useRef, useSyncExternalStore, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { FULL, killSequence } from "@/components/motion/timelines";
import { page } from "@/components/motion/variants";
import { ModeBadge } from "@/components/herd/signals";
import { Sidebar, SidebarBody } from "@/components/ui/sidebar";
import { useLiveEvents } from "@/hooks/use-live-events";
import { useLiveTicks } from "@/hooks/use-live-ticks";
import { useMode } from "@/lib/api/queries";
import { cn } from "@/lib/utils";
import { EventFeed } from "./event-feed";
import { KillSwitch } from "./kill-switch";
import { CommitteeCard, NavItemLink, NavList, RecentChats, SETTINGS, SidebarHeader } from "./nav";
import { SidebarSignOut } from "./sign-out";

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

const SIDEBAR_KEY = "herdr.sidebar.open";

const onStorage = (notify: () => void) => {
  window.addEventListener("storage", notify);
  return () => window.removeEventListener("storage", notify);
};

// The server snapshot is null so the prerendered HTML starts expanded and hydrates without a mismatch.
function useSidebarOpen() {
  const stored = useSyncExternalStore(onStorage, () => localStorage.getItem(SIDEBAR_KEY), () => null);
  const open = stored !== "0";
  const setOpen: Dispatch<SetStateAction<boolean>> = (next) => {
    const value = typeof next === "function" ? next(open) : next;
    localStorage.setItem(SIDEBAR_KEY, value ? "1" : "0");
    window.dispatchEvent(new StorageEvent("storage", { key: SIDEBAR_KEY }));
  };
  return [open, setOpen] as const;
}

function DeskSidebar() {
  const [open, setOpen] = useSidebarOpen();
  return (
    <Sidebar open={open} setOpen={setOpen}>
      <SidebarBody className="justify-between gap-6 overflow-hidden border-r bg-background px-3 dark:bg-background">
        <div className="flex flex-1 flex-col overflow-x-hidden overflow-y-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          <SidebarHeader />
          <NavList />
          <RecentChats />
          <CommitteeCard />
        </div>
        <div className="flex flex-col border-t pt-3">
          <NavItemLink item={SETTINGS} />
          <SidebarSignOut />
        </div>
      </SidebarBody>
    </Sidebar>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const mode = useMode();
  const live = useLiveEvents();
  useLiveTicks();

  return (
    <div className="flex h-dvh w-full flex-col overflow-hidden md:flex-row">
      <a href="#main" className="sr-only z-50 rounded-md bg-brass px-3 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3">
        Skip to content
      </a>
      <DeskSidebar />
      <div id="scroll-root" className="flex min-w-0 flex-1 flex-col overflow-y-auto">
        <header className="sticky top-0 z-30 bg-background/85 backdrop-blur-xl">
          <div className="flex h-14 items-center justify-end gap-2.5 px-4 sm:px-6">
            <NetworkBadge className="mr-auto hidden sm:flex" />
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
          className="mx-auto w-full max-w-[90rem] flex-1 px-4 pb-4 sm:px-8"
        >
          {children}
        </motion.main>
      </div>
    </div>
  );
}
