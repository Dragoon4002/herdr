"use client";

import { ArrowUp, Square } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Button } from "@/components/ui/button";
import { useChat } from "@/hooks/use-chat";
import { ChatMessage } from "./chat-message";

const SUGGESTIONS = ["How does NVDA look?", "Buy $20 HBAR", "Buy $25 NVDA", "Buy $500 TSLA", "Should I add HBAR here?"];

function Intro({ onPick }: { onPick: (s: string) => void }) {
  return (
    <div className="py-6 sm:py-12">
      <h1 className="max-w-[18ch] text-3xl font-light tracking-tight sm:text-[2.75rem] sm:leading-[1.1]">Ask the herd before you trade.</h1>
      <p className="mt-3 max-w-[56ch] text-muted-foreground">
        Every question runs through analysts, a bull and a bear, three risk voices and a portfolio manager. Every trade still has to pass
        your limits.
      </p>
      <ul aria-label="Suggested questions" className="mt-6 flex flex-wrap gap-2">
        {SUGGESTIONS.map((s) => (
          <li key={s}>
            <button
              type="button"
              onClick={() => onPick(s)}
              className="rounded-lg border bg-card px-3 py-1.5 text-sm text-muted-foreground transition-colors hover:border-brass/60 hover:text-foreground"
            >
              {s}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function ChatView() {
  const { turns, isStreaming, send, stop } = useChat();
  const [draft, setDraft] = useState("");
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [turns]);

  const submit = (text: string) => {
    const message = text.trim();
    if (!message || isStreaming) return;
    setDraft("");
    send(message);
    inputRef.current?.focus();
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    submit(draft);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      submit(draft);
    }
  };

  return (
    <div className="flex min-h-[calc(100dvh-6.5rem)] flex-col">
      <div className="flex-1 space-y-6" aria-live="polite" aria-busy={isStreaming}>
        {turns.length === 0 ? (
          <Intro onPick={submit} />
        ) : (
          turns.map((t, i) => <ChatMessage key={t.id} turn={t} streaming={isStreaming && i === turns.length - 1} />)
        )}
        <div ref={endRef} />
      </div>
      <form onSubmit={onSubmit} className="sticky bottom-0 mt-6 bg-gradient-to-t from-background from-70% to-transparent pt-4 pb-2">
        <div className="flex items-end gap-2 rounded-xl border bg-card p-1.5 focus-within:border-brass/60">
          <label htmlFor="chat-input" className="sr-only">
            Message the advisor
          </label>
          <textarea
            id="chat-input"
            ref={inputRef}
            rows={1}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={onKeyDown}
            placeholder="Ask about an asset, or tell Herdr what to buy"
            className="max-h-40 min-h-10 flex-1 resize-none bg-transparent px-2 py-2 outline-none [field-sizing:content] placeholder:text-muted-foreground focus-visible:outline-none"
          />
          {isStreaming ? (
            <Button type="button" size="icon" variant="outline" className="size-10" onClick={stop} aria-label="Stop response">
              <Square aria-hidden />
            </Button>
          ) : (
            <Button type="submit" size="icon" className="size-10" disabled={!draft.trim()} aria-label="Send message">
              <ArrowUp aria-hidden />
            </Button>
          )}
        </div>
        <p className="mt-1.5 px-2 text-xs text-muted-foreground">Enter to send, Shift+Enter for a new line.</p>
      </form>
    </div>
  );
}
