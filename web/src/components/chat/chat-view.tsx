"use client";

import { ArrowDown, CornerDownRight, Gavel, MessageCircle } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useNews } from "@/lib/api/queries";
import { useChat, type ChatTurn } from "@/hooks/use-chat";
import { ChatMessage } from "./chat-message";
import { Composer } from "./composer";

const STARTERS = [
  {
    icon: MessageCircle,
    title: "Ask the herd",
    body: "Prices, positions, risk. Answers come from live Hyperliquid data and your fund.",
    prompt: "How does NVDA look right now?",
    className:
      "bg-gradient-to-br from-brass/35 via-brass/15 to-brass/5 border-brass/20",
  },
  {
    icon: Gavel,
    title: "Convene the committee",
    body: "Analysts, a bull and a bear, three risk voices and a PM debate one token.",
    prompt: "Run the full committee on hBTC",
    className: "bg-gradient-to-br from-white/[0.06] to-transparent",
  },
];

function Hero({
  onSend,
  streaming,
  onStop,
}: {
  onSend: (m: string) => void;
  streaming: boolean;
  onStop: () => void;
}) {
  return (
    <div className="mx-auto flex min-h-[calc(100dvh-8rem)] w-full max-w-3xl flex-col items-center justify-center pb-16">
      {/* eslint-disable-next-line @next/next/no-img-element -- static export serves the mark as-is */}
      <img
        src="/herdr-mark.png"
        alt=""
        width={40}
        height={40}
        className="mb-6 size-10 opacity-90"
      />
      <h1 className="mb-10 text-center text-3xl font-light tracking-tight sm:text-[2.6rem]">
        What should the herd look at?
      </h1>
      <Composer
        className="w-full"
        placeholder="Ask about a token, or tell Herdr what to buy"
        streaming={streaming}
        onSend={onSend}
        onStop={onStop}
      />
      <ul className="mt-8 grid w-full gap-3 sm:grid-cols-2">
        {STARTERS.map(({ icon: Icon, title, body, prompt, className }) => (
          <li key={title}>
            <button
              type="button"
              onClick={() => onSend(prompt)}
              className={`h-full w-full rounded-2xl border p-5 text-left transition-colors hover:border-white/20 ${className}`}
            >
              <span className="flex items-center gap-2 text-[1.05rem]">
                <Icon aria-hidden className="size-4" />
                {title}
              </span>
              <span className="mt-1.5 block text-sm leading-relaxed text-muted-foreground">
                {body}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

function followUps(turns: ChatTurn[]): string[] {
  const asset = turns.findLast((t) => t.verdict)?.verdict?.asset;
  if (!asset)
    return [
      "What is the fund holding right now?",
      "Which token looks strongest today?",
      "Run the full committee on hETH",
    ];
  return [
    `What is the bear case on ${asset}?`,
    `Size a $250 position in ${asset}`,
    `How did ${asset} trade this week?`,
  ];
}

const SNIPPETS = 3;
const ago = (iso: string) => {
  const h = Math.round((Date.now() - Date.parse(iso)) / 3_600_000);
  return h < 1
    ? "just now"
    : h < 24
      ? `${h}h ago`
      : `${Math.round(h / 24)}d ago`;
};

// Headlines for the token the last answer was about, so a finished answer ends with context rather than empty space.
function Snippets({ asset }: { asset?: string }) {
  const items = (useNews(asset).data ?? []).slice(0, SNIPPETS);
  if (!items.length) return null;
  return (
    <section aria-label="Related news" className="space-y-2">
      <h2 className="text-sm text-muted-foreground">
        {asset ? `News on ${asset}` : "Market news"}
      </h2>
      <ul className="grid gap-2 sm:grid-cols-3">
        {items.map((n) => (
          <li key={n.id}>
            <a
              href={n.url}
              target="_blank"
              rel="noreferrer"
              className="flex h-full flex-col justify-between gap-3 rounded-xl border bg-card/60 p-3 text-sm transition-colors hover:border-white/20"
            >
              <span className="line-clamp-3">{n.title}</span>
              <span className="text-xs text-muted-foreground">
                {n.source} · {ago(n.ts)}
              </span>
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}

function useAtBottom(ref: React.RefObject<HTMLDivElement | null>) {
  const [atBottom, setAtBottom] = useState(true);
  useEffect(() => {
    if (!ref.current) return;
    const io = new IntersectionObserver(([e]) => setAtBottom(e.isIntersecting));
    io.observe(ref.current);
    return () => io.disconnect();
  }, [ref]);
  return atBottom;
}

function FollowUps({
  items,
  onPick,
}: {
  items: string[];
  onPick: (s: string) => void;
}) {
  return (
    <ul aria-label="Follow-up questions" className="divide-y border-t">
      {items.map((s) => (
        <li key={s}>
          <button
            type="button"
            onClick={() => onPick(s)}
            className="flex w-full items-center gap-3 py-3.5 text-left text-[0.95rem] text-muted-foreground transition-colors hover:text-foreground"
          >
            <CornerDownRight aria-hidden className="size-4 shrink-0" />
            {s}
          </button>
        </li>
      ))}
    </ul>
  );
}

export function ChatView({
  rail,
  session,
}: {
  rail?: ReactNode;
  session?: string;
}) {
  const { turns, isStreaming, send, stop, loading } = useChat(session);
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const atBottom = useAtBottom(endRef);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [turns]);

  const onSend = (message: string) => {
    send(message);
    inputRef.current?.focus();
  };

  if (loading)
    return (
      <p className="py-24 text-center text-muted-foreground">
        Opening the conversation…
      </p>
    );
  if (turns.length === 0)
    return <Hero onSend={onSend} streaming={isStreaming} onStop={stop} />;

  return (
    <div className="grid gap-10 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <div className="mx-auto flex min-h-[calc(100dvh-3.5rem)] w-full max-w-3xl min-w-0 flex-col">
        <div
          className="flex-1 space-y-8 pt-4"
          aria-live="polite"
          aria-busy={isStreaming}
        >
          {turns.map((t, i) => (
            <ChatMessage
              key={t.id}
              turn={t}
              streaming={isStreaming && i === turns.length - 1}
            />
          ))}
          {!isStreaming && (
            <>
              <Snippets
                asset={turns.findLast((t) => t.verdict)?.verdict?.asset}
              />
              <FollowUps items={followUps(turns)} onPick={onSend} />
            </>
          )}
          <div ref={endRef} />
        </div>
        <div className="sticky bottom-0 mt-2 bg-gradient-to-t from-background from-75% to-transparent pt-4 pb-2">
          {!atBottom && (
            <button
              type="button"
              onClick={() =>
                endRef.current?.scrollIntoView({ behavior: "smooth" })
              }
              aria-label="Scroll to latest"
              className="mx-auto mb-3 grid size-8 place-items-center rounded-full border bg-card text-muted-foreground hover:text-foreground"
            >
              <ArrowDown aria-hidden className="size-4" />
            </button>
          )}
          <Composer
            ref={inputRef}
            placeholder="Ask a follow-up"
            streaming={isStreaming}
            onSend={onSend}
            onStop={stop}
          />
        </div>
      </div>
      {rail && <div className="hidden xl:block">{rail}</div>}
    </div>
  );
}
