"use client";

import { Fragment, type ReactNode } from "react";
import { AssetMark } from "@/components/herd/signals";
import { Flash } from "@/components/markets/live-price";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useHTokens } from "@/lib/api/queries";
import type { HToken } from "@/lib/api/types";
import { formatPrice } from "@/lib/format";

const bare = (symbol: string) => symbol.replace(/^h(?=[A-Z])/, "");

export function TokenTag({ token, text }: { token: HToken; text: string }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span tabIndex={0} className="inline-flex translate-y-0.5 items-center gap-1 rounded-md bg-white/[0.06] px-1.5 align-baseline font-sans text-[0.85em] hover:bg-white/10">
          <AssetMark symbol={token.symbol} size="xs" />
          {text}
        </span>
      </TooltipTrigger>
      <TooltipContent side="top" className="space-y-1 px-3 py-2">
        <p className="flex items-center gap-2 text-sm">
          <AssetMark symbol={token.symbol} size="xs" />
          {token.symbol}
          <span className="text-muted-foreground">{token.source ? `Hyperliquid ${token.source}` : "Fixed $1.00"}</span>
        </p>
        <p className="text-lg font-light">
          <Flash value={Number(token.price)}>{`$${formatPrice(String(token.price))}`}</Flash>
        </p>
      </TooltipContent>
    </Tooltip>
  );
}

// One regex over every known symbol, with or without the h prefix ("NVDA" and "hNVDA" both match).
function tokenMatcher(tokens: HToken[]) {
  const names = tokens.map((t) => bare(t.symbol)).sort((a, b) => b.length - a.length);
  return names.length ? new RegExp(`\\b(h?(?:${names.join("|")}))\\b`, "g") : null;
}

export function useTokenize() {
  const tokens = useHTokens().data ?? [];
  const matcher = tokenMatcher(tokens);
  const bySymbol = new Map(tokens.map((t) => [bare(t.symbol), t]));

  const tokenize = (text: string): ReactNode => {
    if (!matcher) return text;
    return text.split(matcher).map((part, i) => {
      const token = i % 2 === 1 ? bySymbol.get(bare(part)) : undefined;
      return token ? <TokenTag key={i} token={token} text={part} /> : <Fragment key={i}>{part}</Fragment>;
    });
  };

  // Walks a markdown node's children, swapping symbol mentions in plain strings for token chips.
  const withTokens = (children: ReactNode): ReactNode =>
    Array.isArray(children) ? children.map((c, i) => <Fragment key={i}>{withTokens(c)}</Fragment>) : typeof children === "string" ? tokenize(children) : children;

  return withTokens;
}
