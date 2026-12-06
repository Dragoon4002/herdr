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
      <svg aria-hidden viewBox="0 0 28 28" className="size-7">
        <path d="M3 20 Q14 4 25 20" fill="none" stroke="var(--brass)" strokeWidth="1.5" strokeDasharray="2 3" />
        <circle cx="6.5" cy="15" r="2.6" fill="var(--brass)" />
        <circle cx="14" cy="10.5" r="3.2" fill="var(--bone)" />
        <circle cx="21.5" cy="15" r="2.6" fill="var(--brass)" />
      </svg>
      <span className="font-heading text-xl font-bold tracking-tight">herdr</span>
    </span>
  );
}

export function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const approvals = useApprovals();
  const pending = approvals.data?.length ?? 0;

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
                "group relative flex h-10 items-center gap-3 rounded-lg px-3 text-[0.93rem] text-muted-foreground transition-colors hover:bg-raised hover:text-foreground",
                active && "bg-raised text-foreground",
              )}
            >
              {active && <span aria-hidden className="absolute inset-y-2 left-0 w-0.5 rounded-full bg-brass" />}
              <Icon aria-hidden className={cn("size-[1.1rem]", active && "text-brass")} />
              <span className="flex-1">{label}</span>
              {href === "/approvals" && pending > 0 && (
                <span className="num rounded-full bg-brass px-1.5 text-xs font-semibold text-primary-foreground">
                  {pending}
                  <span className="sr-only"> pending</span>
                </span>
              )}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
