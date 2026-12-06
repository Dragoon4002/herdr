"use client";

import { motion } from "motion/react";
import { useEffect, useState } from "react";
import { Answer } from "@/components/chat/answer";
import type { AgentMessage } from "@/lib/transcript";
import { cn } from "@/lib/utils";
import { AgentAvatar } from "./agent-avatar";

const CHARS_PER_FRAME = 14;
const FRAME_MS = 16;

// Each agent's turn arrives whole; revealing it progressively reads like the agent speaking.
function useReveal(text: string, live: boolean) {
  const [shown, setShown] = useState(live ? 0 : text.length);
  useEffect(() => {
    if (!live) return;
    const id = setInterval(() => setShown((n) => (n >= text.length ? n : n + CHARS_PER_FRAME)), FRAME_MS);
    return () => clearInterval(id);
  }, [text, live]);
  return live ? text.slice(0, shown) : text;
}

function Typing() {
  return (
    <span aria-label="Thinking" className="inline-flex gap-1 py-1.5">
      {[0, 1, 2].map((i) => (
        <motion.span key={i} className="size-1.5 rounded-full bg-muted-foreground" animate={{ opacity: [0.3, 1, 0.3] }} transition={{ duration: 1, repeat: Infinity, delay: i * 0.15 }} />
      ))}
    </span>
  );
}

// Bear speaks from the right so the debate reads as two sides of a table.
function Bubble({ msg, live }: { msg: AgentMessage; live: boolean }) {
  const text = useReveal(msg.text, live);
  const right = msg.agent === "bear";
  return (
    <motion.li initial={live ? { opacity: 0, y: 8 } : false} animate={{ opacity: 1, y: 0 }} className={cn("flex items-start gap-3", right && "flex-row-reverse")}>
      <AgentAvatar agent={msg.agent} />
      <div className={cn("max-w-[85%] min-w-0", right && "items-end text-right")}>
        <p className="text-xs text-muted-foreground">{msg.title}</p>
        <div
          className={cn(
            "mt-1 inline-block rounded-2xl bg-card px-4 py-3 text-left",
            right ? "rounded-tr-sm" : "rounded-tl-sm",
            msg.agent === "pm" && "ring-1 ring-brass/40",
          )}
        >
          {msg.pending ? <Typing /> : <Answer text={text} className="font-sans text-[0.95rem] leading-relaxed" />}
        </div>
      </div>
    </motion.li>
  );
}

export function AgentChat({ messages, live = false }: { messages: AgentMessage[]; live?: boolean }) {
  return (
    <ol aria-label="Committee conversation" className="space-y-6">
      {messages.map((m) => (
        <Bubble key={m.key} msg={m} live={live} />
      ))}
    </ol>
  );
}
