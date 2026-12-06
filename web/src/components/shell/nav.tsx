"use client";

import {
  IconArrowsExchange,
  IconBuildingBank,
  IconChartCandle,
  IconGauge,
  IconInbox,
  IconMessageCircle,
  IconPlant2,
  IconScale,
  IconSettings,
  IconUsersGroup,
  IconWallet,
  type Icon,
} from "@tabler/icons-react";
import { motion } from "motion/react";
import { usePathname } from "next/navigation";
import { SidebarLink, useSidebar } from "@/components/ui/sidebar";
import { useApprovals } from "@/lib/api/queries";
import { cn } from "@/lib/utils";

interface NavItem {
  href: string;
  label: string;
  icon: Icon;
}

export const NAV: NavItem[] = [
  { href: "/", label: "Advisor", icon: IconMessageCircle },
  { href: "/committee", label: "Committee", icon: IconUsersGroup },
  { href: "/fund", label: "Fund", icon: IconBuildingBank },
  { href: "/portfolio", label: "Portfolio", icon: IconWallet },
  { href: "/markets", label: "Markets", icon: IconChartCandle },
  { href: "/decisions", label: "Decisions", icon: IconScale },
  { href: "/approvals", label: "Approvals", icon: IconInbox },
  { href: "/orders", label: "Orders", icon: IconArrowsExchange },
  { href: "/strategies", label: "Strategies", icon: IconPlant2 },
  { href: "/limits", label: "Limits", icon: IconGauge },
  { href: "/settings", label: "Settings", icon: IconSettings },
];

const isActive = (pathname: string, href: string) => (href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`));

function Mark() {
  // eslint-disable-next-line @next/next/no-img-element -- static export serves the mark as-is
  return <img src="/herdr-mark.png" alt="" width={24} height={24} className="size-6 shrink-0" />;
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2", className)}>
      <Mark />
      <span className="text-lg tracking-tight">Herdr</span>
    </span>
  );
}

export function SidebarLogo() {
  const { open } = useSidebar();
  return (
    <span className="relative z-20 flex items-center gap-2 py-1">
      <Mark />
      {open && (
        <motion.span initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="whitespace-pre text-neutral-200">
          Herdr Desk
        </motion.span>
      )}
    </span>
  );
}

export function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const pending = useApprovals().data?.length ?? 0;
  return (
    <nav aria-label="Main" className="mt-8 flex flex-col gap-1">
      {NAV.map(({ href, label, icon: Icon }) => {
        const active = isActive(pathname, href);
        const count = href === "/approvals" && pending ? ` · ${pending}` : "";
        return (
          <SidebarLink
            key={href}
            onClick={onNavigate}
            aria-current={active ? "page" : undefined}
            className={cn("rounded-lg", active && "[&_span]:!text-foreground")}
            link={{
              href,
              label: `${label}${count}`,
              icon: <Icon aria-hidden className={cn("h-5 w-5 shrink-0", active ? "text-brass" : "text-neutral-400")} />,
            }}
          />
        );
      })}
    </nav>
  );
}
