"use client";

import {
  ArrowLeftRight,
  CandlestickChart,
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
import Link from "next/link";
import { usePathname } from "next/navigation";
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

const isActive = (pathname: string, href: string) => (href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`));

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2", className)}>
      {/* eslint-disable-next-line @next/next/no-img-element -- static export serves the mark as-is */}
      <img src="/herdr-mark.png" alt="" width={24} height={24} className="size-6" />
      <span className="font-heading text-lg tracking-tight">Herdr</span>
      <span className="rounded-md bg-raised px-1.5 py-0.5 text-[0.7rem] text-muted-foreground max-sm:hidden">Desk</span>
    </span>
  );
}

function PendingCount({ count }: { count: number }) {
  if (!count) return null;
  return (
    <span className="num rounded-full bg-brass px-1.5 text-[0.7rem] leading-4 text-primary-foreground">
      {count}
      <span className="sr-only"> pending</span>
    </span>
  );
}

export function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const pending = useApprovals().data?.length ?? 0;
  return (
    <ul className="space-y-0.5">
      {NAV.map(({ href, label, icon: Icon }) => {
        const active = isActive(pathname, href);
        return (
          <li key={href}>
            <Link
              href={href}
              onClick={onNavigate}
              aria-current={active ? "page" : undefined}
              className={cn(
                "relative flex h-9 items-center gap-3 rounded-lg px-3 text-sm transition-colors",
                active ? "bg-raised text-foreground" : "text-muted-foreground hover:bg-raised/60 hover:text-foreground",
              )}
            >
              {active && <span aria-hidden className="absolute top-2 bottom-2 left-0 w-0.5 rounded-full bg-brass" />}
              <Icon aria-hidden className={cn("size-4", active && "text-brass")} />
              <span className="flex-1">{label}</span>
              {href === "/approvals" && <PendingCount count={pending} />}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
