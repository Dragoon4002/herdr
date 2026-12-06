"use client";

import { ArrowDown, ArrowLeftRight, CornerDownRight, Gavel, LineChart, Newspaper, Sprout, Wallet } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useNews } from "@/lib/api/queries";
import { useChat, type ChatTurn } from "@/hooks/use-chat";
import { ChatMessage } from "./chat-message";
import { Composer } from "./composer";

// Each starter shows off one part of the desk during a demo: forecast chart, committee debate, fund, strategy compiler.
const STARTERS = [
  { icon: LineChart, title: "Forecast", prompt: "How does hBTC look right now? Show me the Kronos forecast for the next 24 hours." },
  { icon: Gavel, title: "Committee debate", prompt: "Run the full committee on hETH and tell me whether we should buy." },
  { icon: Wallet, title: "Fund check", prompt: "What is the fund holding right now and how is it performing?" },
  { icon: ArrowLeftRight, title: "Rebalance idea", prompt: "Should I move 20% of the fund from hETH into hNVDA? Weigh the risk." },
  { icon: Newspaper, title: "News impact", prompt: "What is the latest news on hNVDA and how could it move the price?" },
  { icon: Sprout, title: "Build a strategy", prompt: "Create a strategy: buy hHBAR when RSI drops below 30 and Kronos p_up is above 70%, sell when RSI passes 65, 3% stop." },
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
    <div className="mx-auto flex min-h-[calc(100dvh-8rem)] w-full max-w-4xl flex-col items-center justify-center pb-16">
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
      <ul aria-label="Try one of these" className="mt-8 grid w-full gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
        {STARTERS.map(({ icon: Icon, title, prompt }) => (
          <li key={title}>
            <button
              type="button"
              onClick={() => onSend(prompt)}
              className="flex h-full w-full flex-col gap-2 rounded-2xl border bg-card/50 p-4 text-left transition-colors hover:border-brass/40 hover:bg-card"
            >
              <span className="flex items-center gap-2 text-sm text-brass">
                <Icon aria-hidden className="size-4" />
                {title}
              </span>
              <span className="text-sm leading-relaxed text-muted-foreground">{prompt}</span>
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
        <div className="sticky bottom-0 z-20 mt-2 bg-gradient-to-t from-background from-75% to-transparent pt-4 pb-2">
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
