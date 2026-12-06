"use client";

import { useId, type KeyboardEvent } from "react";
import { motion } from "motion/react";

type Props<T extends string> = { tabs: readonly T[]; active: T; onChange: (tab: T) => void; label: string; idPrefix: string };

// Ghost TabSwitcher: pill track with a sliding highlight, wired as an ARIA tablist.
export function TabSwitcher<T extends string>({ tabs, active, onChange, label, idPrefix }: Props<T>) {
  const pillId = useId();
  function onKey(e: KeyboardEvent) {
    if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
    const next = tabs[(tabs.indexOf(active) + (e.key === "ArrowRight" ? 1 : tabs.length - 1)) % tabs.length];
    onChange(next);
    document.getElementById(`${idPrefix}-tab-${next}`)?.focus();
  }
  return (
    <div role="tablist" aria-label={label} onKeyDown={onKey} className="flex items-center rounded-full border border-border bg-background/40 p-1">
      {tabs.map((tab) => (
        <button
          key={tab}
          id={`${idPrefix}-tab-${tab}`}
          role="tab"
          type="button"
          aria-selected={active === tab}
          aria-controls={`${idPrefix}-panel`}
          tabIndex={active === tab ? 0 : -1}
          onClick={() => onChange(tab)}
          className={`relative flex-1 rounded-full px-6 py-2 text-sm transition-colors ${active === tab ? "text-foreground" : "text-muted-foreground hover:text-foreground"}`}
        >
          {active === tab && <motion.span layoutId={pillId} className="absolute inset-0 rounded-full bg-secondary" transition={{ type: "spring", stiffness: 400, damping: 30 }} />}
          <span className="relative z-10">{tab}</span>
        </button>
      ))}
    </div>
  );
}
