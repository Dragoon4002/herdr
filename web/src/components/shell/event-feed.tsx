"use client";

import { AlertOctagon, AlertTriangle, Bell, Radio } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import Link from "next/link";
import { useState } from "react";
import { listItem } from "@/components/motion/variants";
import { EmptyBlock, QueryState } from "@/components/herd/query-state";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import type { StreamStatus } from "@/hooks/use-sse";
import { useEventLog } from "@/lib/api/queries";
import type { HerdrEvent } from "@/lib/api/types";
import { describeEvent, isFeedEvent } from "@/lib/events";
import { timeAgo } from "@/lib/format";
import { cn } from "@/lib/utils";

const SEVERITY_ICON = { info: Radio, warn: AlertTriangle, critical: AlertOctagon };
const SEVERITY_TEXT = { info: "text-sky", warn: "text-brass", critical: "text-bear" };

export function EventRow({ event, onNavigate }: { event: HerdrEvent; onNavigate?: () => void }) {
  const { title, href } = describeEvent(event);
  const Icon = SEVERITY_ICON[event.severity];
  const body = (
    <>
      <Icon aria-hidden className={cn("mt-0.5 size-4 shrink-0", SEVERITY_TEXT[event.severity])} />
      <span className="min-w-0 flex-1">
        <span className="block break-words text-sm">{title}</span>
        <span className="mt-0.5 flex flex-wrap gap-x-2.5 text-xs text-muted-foreground">
          <time dateTime={event.ts}>{timeAgo(event.ts)}</time>
          <span>{event.source}</span>
          {event.depth > 0 && <span>after an agent decision</span>}
        </span>
      </span>
    </>
  );
  const cls = "flex gap-3 rounded-lg px-2.5 py-2.5";
  return href ? (
    <Link href={href} onClick={onNavigate} className={cn(cls, "hover:bg-raised")}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  );
}

export function EventList({ onNavigate, limit }: { onNavigate?: () => void; limit?: number }) {
  const events = useEventLog();
  return (
    <QueryState
      query={events}
      label="events"
      isEmpty={(d) => d.length === 0}
      empty={<EmptyBlock title="Quiet so far">Monitors, fills and risk checks show up here the moment they happen.</EmptyBlock>}
    >
      {(list) => (
        <ol aria-live="polite" className="space-y-0.5">
          <AnimatePresence initial={false}>
            {list.filter(isFeedEvent).slice(0, limit).map((e) => (
              <motion.li key={e.id} layout variants={listItem} initial="initial" animate="enter">
                <EventRow event={e} onNavigate={onNavigate} />
              </motion.li>
            ))}
          </AnimatePresence>
        </ol>
      )}
    </QueryState>
  );
}

interface EventFeedProps {
  unread: number;
  status: StreamStatus;
  onOpen: () => void;
}

export function EventFeed({ unread, status, onOpen }: EventFeedProps) {
  const [open, setOpen] = useState(false);
  return (
    <Sheet
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (o) onOpen();
      }}
    >
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" className="relative size-9" aria-label={unread ? `Event feed, ${unread} new` : "Event feed"}>
          <Bell aria-hidden className="size-[1.1rem]" />
          {unread > 0 && <span aria-hidden className="absolute top-1.5 right-1.5 size-2 rounded-full bg-brass ring-2 ring-background" />}
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full gap-0 sm:max-w-md">
        <SheetHeader className="border-b">
          <SheetTitle className="font-heading text-lg">Live events</SheetTitle>
          <SheetDescription className="flex items-center gap-2">
            <span aria-hidden className={cn("size-1.5 rounded-full", status === "open" ? "bg-bull" : "bg-brass animate-pulse")} />
            {status === "open" ? "Connected to the event stream" : "Reconnecting to the event stream…"}
          </SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto p-2">
          <EventList onNavigate={() => setOpen(false)} />
        </div>
      </SheetContent>
    </Sheet>
  );
}
