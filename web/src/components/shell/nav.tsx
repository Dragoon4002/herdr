"use client";

import {
  IconArrowsExchange,
  IconBuildingBank,
  IconChartCandle,
  IconGauge,
  IconInbox,
  IconLayoutSidebar,
  IconMessageCircle,
  IconPlant2,
  IconScale,
  IconSettings,
  IconUsersGroup,
  IconWallet,
  type Icon,
} from "@tabler/icons-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { SidebarLink, useSidebar } from "@/components/ui/sidebar";
import { useApprovals, useChatSessions } from "@/lib/api/queries";
import { cn } from "@/lib/utils";

interface NavItem {
  href: string;
  label: string;
  icon: Icon;
}

interface NavSection {
  title?: string;
  items: NavItem[];
}

export const SECTIONS: NavSection[] = [
  {
    items: [
      { href: "/", label: "Advisor", icon: IconMessageCircle },
      { href: "/committee", label: "Committee", icon: IconUsersGroup },
    ],
  },
  {
    title: "Fund",
    items: [
      { href: "/fund", label: "Vault", icon: IconBuildingBank },
      { href: "/portfolio", label: "Portfolio", icon: IconWallet },
      { href: "/markets", label: "Markets", icon: IconChartCandle },
    ],
  },
  {
    title: "Activity",
    items: [
      { href: "/decisions", label: "Decisions", icon: IconScale },
      { href: "/approvals", label: "Approvals", icon: IconInbox },
      { href: "/orders", label: "Orders", icon: IconArrowsExchange },
    ],
  },
  {
    title: "Automation",
    items: [
      { href: "/strategies", label: "Strategies", icon: IconPlant2 },
      { href: "/limits", label: "Limits", icon: IconGauge },
    ],
  },
];

export const SETTINGS: NavItem = { href: "/settings", label: "Settings", icon: IconSettings };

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

const fade = { initial: { opacity: 0 }, animate: { opacity: 1 }, exit: { opacity: 0 } };

export function SidebarHeader() {
  const { open, setOpen } = useSidebar();
  const toggle = () => setOpen((o) => !o);
  return (
    <div className="flex h-8 items-center justify-between">
      <button type="button" onClick={toggle} aria-label={open ? "Collapse sidebar" : "Expand sidebar"} aria-expanded={open} className="flex items-center gap-2">
        <Mark />
        {open && (
          <motion.span {...fade} className="text-lg tracking-tight whitespace-pre text-foreground">
            herdr
          </motion.span>
        )}
      </button>
      {open && (
        <motion.button {...fade} type="button" onClick={toggle} aria-label="Collapse sidebar" className="text-neutral-400 hover:text-foreground">
          <IconLayoutSidebar aria-hidden className="size-5" />
        </motion.button>
      )}
    </div>
  );
}

export function NavItemLink({ item, onNavigate, badge }: { item: NavItem; onNavigate?: () => void; badge?: number }) {
  const active = isActive(usePathname(), item.href);
  const Icon = item.icon;
  return (
    <SidebarLink
      onClick={onNavigate}
      aria-current={active ? "page" : undefined}
      className={cn("rounded-lg px-1", active && "[&_span]:!text-foreground")}
      link={{
        href: item.href,
        label: badge ? `${item.label} · ${badge}` : item.label,
        icon: <Icon aria-hidden className={cn("h-5 w-5 shrink-0", active ? "text-brass" : "text-neutral-400")} />,
      }}
    />
  );
}

function SectionTitle({ title }: { title: string }) {
  const { open } = useSidebar();
  return (
    <AnimatePresence initial={false}>
      {open ? (
        <motion.p {...fade} className="mb-1 px-1 text-sm whitespace-pre text-neutral-500">
          {title}
        </motion.p>
      ) : (
        <span aria-hidden className="mx-auto my-2 block h-px w-5 bg-white/10" />
      )}
    </AnimatePresence>
  );
}

export function NavList({ onNavigate }: { onNavigate?: () => void }) {
  const pending = useApprovals().data?.length ?? 0;
  return (
    <nav aria-label="Main" className="mt-8 flex flex-col gap-6">
      {SECTIONS.map((section, i) => (
        <div key={section.title ?? i}>
          {section.title && <SectionTitle title={section.title} />}
          <div className="flex flex-col">
            {section.items.map((item) => (
              <NavItemLink key={item.href} item={item} onNavigate={onNavigate} badge={item.href === "/approvals" ? pending : undefined} />
            ))}
          </div>
        </div>
      ))}
    </nav>
  );
}

const RECENT_CHATS = 8;

export function RecentChats() {
  const { open } = useSidebar();
  const sessions = (useChatSessions().data ?? []).slice(0, RECENT_CHATS);
  if (!open || !sessions.length) return null;
  return (
    <motion.div {...fade} className="mt-6">
      <p className="mb-1 px-1 text-sm text-neutral-500">Recent chats</p>
      <ul className="flex flex-col">
        {sessions.map((c) => (
          <li key={c.id}>
            <Link href={`/?session=${c.id}`} title={c.title} className="block truncate rounded-lg px-1 py-1.5 text-sm text-neutral-300 hover:text-foreground">
              {c.title || "Untitled chat"}
            </Link>
          </li>
        ))}
      </ul>
    </motion.div>
  );
}

export function CommitteeCard() {
  const { open } = useSidebar();
  if (!open) return null;
  return (
    <motion.div {...fade} className="mt-6 rounded-xl border p-3">
      <p className="text-sm">Convene the committee</p>
      <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">Agents debate several tokens at once.</p>
      <Link href="/committee" className="mt-3 block rounded-lg bg-raised py-2 text-center text-sm hover:bg-white/10">
        Start a debate
      </Link>
    </motion.div>
  );
}
