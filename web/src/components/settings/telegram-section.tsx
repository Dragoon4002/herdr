"use client";

import { CheckCircle2, Send } from "lucide-react";
import { useState, type FormEvent } from "react";
import { QueryState } from "@/components/herd/query-state";
import { FieldError } from "@/components/onboarding/step-frame";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage } from "@/lib/api/client";
import { useSaveTelegram, useTelegram } from "@/lib/api/queries";

function TelegramForm({ connected }: { connected: boolean }) {
  const save = useSaveTelegram();
  const [token, setToken] = useState("");
  const [chatId, setChatId] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(
      { bot_token: token, chat_id: chatId.trim() },
      {
        onSuccess: () => {
          setToken("");
          setChatId("");
        },
      },
    );
  };
  return (
    <form onSubmit={submit} className="max-w-xl space-y-3">
      <div className="grid gap-3 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <div className="space-y-1.5">
          <Label htmlFor="telegram-token">Bot token</Label>
          <Input id="telegram-token" type="password" autoComplete="off" className="h-10 font-mono" placeholder="123456:ABC-…" value={token} onChange={(e) => setToken(e.target.value)} />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="telegram-chat">Chat id</Label>
          <Input id="telegram-chat" inputMode="numeric" autoComplete="off" className="h-10 font-mono" value={chatId} onChange={(e) => setChatId(e.target.value)} />
        </div>
      </div>
      {save.isError && <FieldError id="telegram-error">{errorMessage(save.error)}</FieldError>}
      <Button type="submit" variant="outline" className="h-10" disabled={!token || !chatId.trim() || save.isPending}>
        <Send aria-hidden /> {save.isPending ? "Saving…" : connected ? "Save new bot" : "Save and connect"}
      </Button>
    </form>
  );
}

export function TelegramSection() {
  const telegram = useTelegram();
  return (
    <div className="space-y-4">
      <p className="max-w-[65ch] text-sm text-muted-foreground">
        Get alerts and approve trades from your phone. Create a bot with @BotFather, send it any message, then paste its token and your chat id (ask
        @userinfobot for it).
      </p>
      <QueryState query={telegram} label="Telegram settings">
        {(t) => (
          <>
            {t.configured ? (
              <p role="status" className="flex items-center gap-2 text-sm text-bull">
                <CheckCircle2 aria-hidden className="size-4" /> Connected to chat {t.chat_id}.
              </p>
            ) : (
              <p className="text-sm">Not connected.</p>
            )}
            <TelegramForm connected={t.configured} />
          </>
        )}
      </QueryState>
    </div>
  );
}
