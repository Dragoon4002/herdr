"use client";

import type { ReactNode } from "react";
import Markdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import { cn } from "@/lib/utils";
import { useTokenize } from "./token-tag";

type Wrap = (children: ReactNode) => ReactNode;

function components(tokens: Wrap): Components {
  return {
    p: ({ children }) => <p className="my-4 first:mt-0 last:mb-0">{tokens(children)}</p>,
    h1: ({ children }) => <h3 className="mt-8 mb-3 font-sans text-xl font-normal">{tokens(children)}</h3>,
    h2: ({ children }) => <h3 className="mt-8 mb-3 font-sans text-lg font-normal">{tokens(children)}</h3>,
    h3: ({ children }) => <h4 className="mt-6 mb-2 font-sans text-base font-normal">{tokens(children)}</h4>,
    strong: ({ children }) => <strong className="font-semibold text-foreground">{tokens(children)}</strong>,
    em: ({ children }) => <em>{tokens(children)}</em>,
    ul: ({ children }) => <ul className="my-4 list-disc space-y-2 pl-6 marker:text-muted-foreground">{children}</ul>,
    ol: ({ children }) => <ol className="my-4 list-decimal space-y-2 pl-6 marker:text-muted-foreground">{children}</ol>,
    li: ({ children }) => <li className="pl-1">{tokens(children)}</li>,
    a: ({ href, children }) => (
      <a href={href} target="_blank" rel="noreferrer" className="text-brass underline-offset-4 hover:underline">
        {children}
      </a>
    ),
    code: ({ children }) => <code className="rounded bg-white/[0.06] px-1.5 py-0.5 font-mono text-[0.8em]">{children}</code>,
    hr: () => <hr className="my-6 border-white/10" />,
    table: ({ children }) => (
      <div className="my-6 overflow-x-auto rounded-xl border">
        <table className="w-full border-collapse font-sans text-sm">{children}</table>
      </div>
    ),
    thead: ({ children }) => <thead className="bg-white/[0.03] text-muted-foreground">{children}</thead>,
    th: ({ children }) => <th className="px-4 py-2.5 text-left font-normal">{tokens(children)}</th>,
    td: ({ children }) => <td className="num border-t px-4 py-2.5 align-top">{tokens(children)}</td>,
  };
}

export function Answer({ text, className }: { text: string; className?: string }) {
  const tokens = useTokenize();
  return (
    <div className={cn("font-serif text-[1.15rem] leading-[1.75] text-foreground/90", className)}>
      <Markdown remarkPlugins={[remarkGfm]} components={components(tokens)}>
        {text}
      </Markdown>
    </div>
  );
}
