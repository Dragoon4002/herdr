"use client";

import { ArrowUp, Gavel, MessageCircle, Square } from "lucide-react";
import { forwardRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { cn } from "@/lib/utils";

export type ComposerMode = "ask" | "committee";

const MODES: { id: ComposerMode; label: string; icon: typeof Gavel }[] = [
  { id: "ask", label: "Ask", icon: MessageCircle },
  { id: "committee", label: "Committee", icon: Gavel },
];

// Committee mode is a phrasing shortcut: the advisor already routes "run the committee" to the committee tool.
const toMessage = (text: string, mode: ComposerMode) => (mode === "committee" ? `Run the full committee on ${text}` : text);

interface ComposerProps {
  placeholder: string;
  streaming: boolean;
  onSend: (message: string) => void;
  onStop: () => void;
  className?: string;
}

export const Composer = forwardRef<HTMLTextAreaElement, ComposerProps>(function Composer({ placeholder, streaming, onSend, onStop, className }, ref) {
  const [draft, setDraft] = useState("");
  const [mode, setMode] = useState<ComposerMode>("ask");

  const submit = () => {
    const text = draft.trim();
    if (!text || streaming) return;
    setDraft("");
    onSend(toMessage(text, mode));
  };
  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    submit();
  };
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      submit();
    }
  };

  return (
    <form onSubmit={onSubmit} className={cn("rounded-3xl border bg-card px-4 pt-3 pb-3 shadow-2xl shadow-black/30 transition-colors focus-within:border-white/20", className)}>
      <label htmlFor="chat-input" className="sr-only">
        Message the advisor
      </label>
      <textarea
        id="chat-input"
        ref={ref}
        rows={2}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={onKeyDown}
        placeholder={mode === "committee" ? "Which token should the committee debate? e.g. NVDA" : placeholder}
        className="max-h-48 min-h-12 w-full resize-none bg-transparent px-1 text-[1.05rem] outline-none [field-sizing:content] placeholder:text-muted-foreground/70"
      />
      <div className="mt-2 flex items-center justify-between gap-3">
        <div role="radiogroup" aria-label="Mode" className="flex rounded-full border bg-background/60 p-0.5">
          {MODES.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              role="radio"
              aria-checked={mode === id}
              onClick={() => setMode(id)}
              className={cn(
                "inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-sm transition-colors",
                mode === id ? "bg-raised text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              <Icon aria-hidden className="size-3.5" />
              {label}
            </button>
          ))}
        </div>
        {streaming ? (
          <button type="button" onClick={onStop} aria-label="Stop response" className="grid size-9 place-items-center rounded-full border text-foreground hover:bg-raised">
            <Square aria-hidden className="size-3.5" />
          </button>
        ) : (
          <button
            type="submit"
            disabled={!draft.trim()}
            aria-label="Send message"
            className="grid size-9 place-items-center rounded-full bg-foreground text-background transition-opacity disabled:opacity-30"
          >
            <ArrowUp aria-hidden className="size-4" />
          </button>
        )}
      </div>
    </form>
  );
});
