"use client";

import { Check } from "lucide-react";
import { useState } from "react";
import { useStocksNotice } from "@/components/markets/stocks-notice";
import { QueryState } from "@/components/herd/query-state";
import { Button } from "@/components/ui/button";
import { useStored } from "@/hooks/use-stored";
import { useTokens } from "@/lib/api/queries";
import type { SodaxToken } from "@/lib/api/types";
import { DEFAULT_WATCHLIST, PREF } from "@/lib/prefs";
import { AssetMark } from "@/components/herd/signals";
import { cn } from "@/lib/utils";
import { StepFrame } from "./step-frame";

const GROUPS: { title: string; kinds: SodaxToken["kind"][] }[] = [
  { title: "Crypto on Hedera", kinds: ["native", "crypto"] },
  { title: "Tokenized stocks", kinds: ["stock"] },
  { title: "Stablecoins", kinds: ["stable"] },
];

function Chip({ token, on, onToggle }: { token: SodaxToken; on: boolean; onToggle: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onToggle}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-sm transition-colors",
        on ? "border-brass bg-brass/10 text-brass" : "hover:border-foreground/30",
      )}
    >
      {on && <Check aria-hidden className="size-3.5" />}
      <AssetMark symbol={token.symbol} kind={token.kind} size="xs" />
      <span className="">{token.symbol}</span>
      <span className="text-muted-foreground">{token.name}</span>
    </button>
  );
}

export function WatchlistStep({ onDone }: { onDone: () => void }) {
  const tokens = useTokens();
  const [stored, setStored] = useStored(PREF.watchlist, DEFAULT_WATCHLIST);
  const [picked, setPicked] = useState(() => new Set(stored));
  const notice = useStocksNotice();

  const toggle = (t: SodaxToken) => {
    const flip = () =>
      setPicked((prev) => {
        const next = new Set(prev);
        if (next.has(t.symbol)) next.delete(t.symbol);
        else next.add(t.symbol);
        return next;
      });
    if (t.kind === "stock" && !picked.has(t.symbol)) notice.guard(flip);
    else flip();
  };

  return (
    <StepFrame
      title="What should Herdr watch?"
      description="The watchlist feeds the morning brief and live prices. Everything here trades on Hedera through SaucerSwap or SODAX."
      footer={
        <Button
          className="h-10 px-5"
          disabled={!picked.size}
          onClick={() => {
            setStored([...picked]);
            onDone();
          }}
        >
          Save watchlist ({picked.size})
        </Button>
      }
    >
      <QueryState query={tokens} label="markets">
        {(list) => (
          <div className="space-y-6">
            {GROUPS.map((g) => (
              <div key={g.title}>
                <h2 className="mb-2.5 text-sm font-normal text-muted-foreground">{g.title}</h2>
                <div className="flex flex-wrap gap-2">
                  {list
                    .filter((t) => g.kinds.includes(t.kind))
                    .map((t) => (
                      <Chip key={t.symbol} token={t} on={picked.has(t.symbol)} onToggle={() => toggle(t)} />
                    ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </QueryState>
      {notice.dialog}
    </StepFrame>
  );
}
