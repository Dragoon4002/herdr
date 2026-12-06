"use client";

import {
  ArrowLeftRight,
  CandlestickChart,
  ChevronDown,
  Gauge,
  Inbox,
  Landmark,
  MessagesSquare,
  Scale,
  Settings,
  Sprout,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import { motion } from "motion/react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { useApprovals } from "@/lib/api/queries";
import { cn } from "@/lib/utils";

interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
}

export const NAV: NavItem[] = [
  { href: "/", label: "Advisor", icon: MessagesSquare },
  { href: "/fund", label: "Fund", icon: Landmark },
  { href: "/portfolio", label: "Portfolio", icon: Wallet },
  { href: "/markets", label: "Markets", icon: CandlestickChart },
  { href: "/decisions", label: "Decisions", icon: Scale },
  { href: "/approvals", label: "Approvals", icon: Inbox },
  { href: "/orders", label: "Orders", icon: ArrowLeftRight },
  { href: "/strategies", label: "Strategies", icon: Sprout },
  { href: "/limits", label: "Limits", icon: Gauge },
  { href: "/settings", label: "Settings", icon: Settings },
];

// The top bar shows the daily screens; the rest sit under More, like the Ghost app.
const PRIMARY_COUNT = 6;

const isActive = (pathname: string, href: string) => (href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`));

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2", className)}>
      {/* eslint-disable-next-line @next/next/no-img-element -- static export serves the mark as-is */}
      <img src="/herdr-mark.png" alt="" width={28} height={28} className="size-7" />
      <span className="font-heading text-xl font-bold tracking-tight">Herdr</span>
    </span>
  );
}

function PendingCount({ count }: { count: number }) {
  if (!count) return null;
  return (
    <span className="num relative z-10 ml-1.5 rounded-full bg-brass px-1.5 text-[0.7rem] font-semibold text-[#1a1020]">
      {count}
      <span className="sr-only"> pending</span>
    </span>
  );
}

export function TopNav() {
  const pathname = usePathname();
  const pending = useApprovals().data?.length ?? 0;
  const more = NAV.slice(PRIMARY_COUNT);
  const moreActive = more.some((n) => isActive(pathname, n.href));
  return (
    <ul className="flex items-center gap-0.5">
      {NAV.slice(0, PRIMARY_COUNT).map(({ href, label }) => {
        const active = isActive(pathname, href);
        return (
          <li key={href}>
            <Link
              href={href}
              aria-current={active ? "page" : undefined}
              className={cn(
                "relative flex items-center rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors xl:px-4",
                active ? "text-background" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {active && (
                <motion.span layoutId="nav-pill" className="absolute inset-0 rounded-full bg-foreground" transition={{ type: "spring", stiffness: 400, damping: 30 }} />
              )}
              <span className="relative z-10">{label}</span>
              {href === "/approvals" && <PendingCount count={pending} />}
            </Link>
          </li>
        );
      })}
      <li>
        <DropdownMenu>
          <DropdownMenuTrigger
            className={cn(
              "flex items-center gap-1 rounded-full px-3.5 py-1.5 text-sm font-medium transition-colors xl:px-4",
              moreActive ? "bg-foreground text-background" : "text-muted-foreground hover:text-foreground",
            )}
          >
            More <ChevronDown aria-hidden className="size-3.5" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-48 rounded-xl">
            {more.map(({ href, label, icon: Icon }) => (
              <DropdownMenuItem key={href} asChild>
                <Link href={href} aria-current={isActive(pathname, href) ? "page" : undefined} className="gap-2 px-3 py-2">
                  <Icon aria-hidden className="size-4 text-muted-foreground" />
                  {label}
                </Link>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </li>
    </ul>
  );
}

export function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const pending = useApprovals().data?.length ?? 0;
  return (
    <ul className="space-y-1">
      {NAV.map(({ href, label, icon: Icon }) => {
        const active = isActive(pathname, href);
        return (
          <li key={href}>
            <Link
              href={href}
              onClick={onNavigate}
              aria-current={active ? "page" : undefined}
              className={cn(
                "flex h-10 items-center gap-3 rounded-full px-4 text-sm font-medium transition-colors",
                active ? "bg-foreground text-background" : "text-muted-foreground hover:bg-accent hover:text-foreground",
              )}
            >
              <Icon aria-hidden className="size-4" />
              <span className="flex-1">{label}</span>
              {href === "/approvals" && <PendingCount count={pending} />}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
