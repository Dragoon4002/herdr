"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";

const RESET_MS = 1600;

// Brave and unfocused documents can reject the async clipboard, so fall back to a hidden textarea.
async function copyText(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    return;
  } catch {}
  const el = document.createElement("textarea");
  el.value = value;
  el.setAttribute("readonly", "");
  el.style.position = "fixed";
  el.style.opacity = "0";
  document.body.appendChild(el);
  el.select();
  document.execCommand("copy");
  el.remove();
}

export function CopyButton({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={async () => {
        await copyText(value);
        setCopied(true);
        setTimeout(() => setCopied(false), RESET_MS);
      }}
      aria-label={copied ? "Copied" : label}
    >
      {copied ? <Check aria-hidden className="text-bull" /> : <Copy aria-hidden />}
      {copied ? "Copied" : "Copy"}
    </Button>
  );
}
