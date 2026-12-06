"use client";

import { Bot, CheckCircle2, Terminal, XCircle } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { errorMessage } from "@/lib/api/client";
import { useAddLlmConnection, useSaveLlmRoles, useTestLlmConnection } from "@/lib/api/queries";
import type { LlmConnection, LlmTestResult } from "@/lib/api/types";
import { cn } from "@/lib/utils";
import { FieldError, StepFrame } from "./step-frame";

export const PROVIDERS = [
  { id: "openai", name: "OpenAI-compatible", base_url: "https://api.openai.com/v1", needsKey: true },
  { id: "openrouter", name: "OpenRouter", base_url: "https://openrouter.ai/api/v1", needsKey: true },
  { id: "anthropic", name: "Anthropic API", base_url: "https://api.anthropic.com/v1", needsKey: true },
  { id: "ollama", name: "Ollama on this machine", base_url: "http://ollama:11434/v1", needsKey: false },
];

export function ConnectForm({ onConnected }: { onConnected: (c: LlmConnection) => void }) {
  const add = useAddLlmConnection();
  const [providerId, setProviderId] = useState(PROVIDERS[1].id);
  const provider = PROVIDERS.find((p) => p.id === providerId)!;
  const [baseUrl, setBaseUrl] = useState(provider.base_url);
  const [apiKey, setApiKey] = useState("");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate({ provider: provider.name, base_url: baseUrl, api_key: apiKey }, { onSuccess: onConnected });
  };

  return (
    <form onSubmit={submit} className="grid max-w-xl gap-4 sm:grid-cols-2">
      <div className="space-y-1.5">
        <Label htmlFor="llm-provider">Provider</Label>
        <Select
          value={providerId}
          onValueChange={(id) => {
            setProviderId(id);
            setBaseUrl(PROVIDERS.find((p) => p.id === id)!.base_url);
          }}
        >
          <SelectTrigger id="llm-provider" className="h-10 w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PROVIDERS.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {p.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="llm-url">Base URL</Label>
        <Input id="llm-url" type="url" className="h-10" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} required />
      </div>
      {provider.needsKey && (
        <div className="space-y-1.5 sm:col-span-2">
          <Label htmlFor="llm-key">API key</Label>
          <Input id="llm-key" type="password" autoComplete="off" className="h-10" value={apiKey} onChange={(e) => setApiKey(e.target.value)} required />
        </div>
      )}
      {add.isError && (
        <div className="sm:col-span-2">
          <FieldError id="llm-error">{errorMessage(add.error)}</FieldError>
        </div>
      )}
      <div className="sm:col-span-2">
        <Button type="submit" variant="outline" className="h-10" disabled={add.isPending}>
          {add.isPending ? "Finding models…" : "Connect and find models"}
        </Button>
      </div>
    </form>
  );
}

function TestLine({ ok, label }: { ok: boolean; label: string }) {
  const Icon = ok ? CheckCircle2 : XCircle;
  return (
    <li className="flex items-center gap-2 text-sm">
      <Icon aria-hidden className={cn("size-4", ok ? "text-bull" : "text-bear")} />
      {label}: {ok ? "passed" : "failed"}
    </li>
  );
}

export function RolePicker({ connection, onSaved }: { connection: LlmConnection; onSaved: () => void }) {
  const test = useTestLlmConnection();
  const save = useSaveLlmRoles();
  const [deep, setDeep] = useState(connection.models[0]);
  const [quick, setQuick] = useState(connection.models.at(-1)!);
  const result = test.data as LlmTestResult | undefined;

  const pick = (id: string, label: string, value: string, set: (v: string) => void, hint: string) => (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} onValueChange={set}>
        <SelectTrigger id={id} className="h-10 w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {connection.models.map((m) => (
            <SelectItem key={m} value={m}>
              {m}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <p className="text-xs text-muted-foreground">{hint}</p>
    </div>
  );

  return (
    <div className="max-w-xl space-y-4 rounded-xl border p-4">
      <p className="text-sm">
        Connected to <span className="font-semibold">{connection.provider}</span>. Found {connection.models.length} models.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        {pick("role-deep", "Deep model", deep, setDeep, "Committee, debate and portfolio manager.")}
        {pick("role-quick", "Quick model", quick, setQuick, "Chat replies, parsing, summaries.")}
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" variant="outline" className="h-9" disabled={test.isPending} onClick={() => test.mutate(connection.id)}>
          {test.isPending ? "Testing…" : "Test tool calls and JSON"}
        </Button>
        {result && (
          <ul aria-label="Model test results" className="flex flex-wrap gap-x-4">
            <TestLine ok={result.tool_call} label="Tool call" />
            <TestLine ok={result.json} label="JSON output" />
          </ul>
        )}
        {test.isError && <FieldError id="test-error">{errorMessage(test.error)}</FieldError>}
      </div>
      <Button type="button" className="h-10" disabled={!result?.ok || save.isPending} onClick={() => save.mutate({ deep, quick }, { onSuccess: onSaved })}>
        {save.isPending ? "Saving…" : "Use these models"}
      </Button>
      {!result?.ok && <p className="text-xs text-muted-foreground">Run the test first. Models that fail either check can’t run the committee.</p>}
    </div>
  );
}

export function ModelStep({ onDone }: { onDone: (ownAgent: boolean) => void }) {
  const [choice, setChoice] = useState<"herdr" | "own">("herdr");
  const [connection, setConnection] = useState<LlmConnection | null>(null);

  const option = (value: "herdr" | "own", Icon: typeof Bot, title: string, body: string) => (
    <label
      className={cn(
        "flex cursor-pointer gap-3 rounded-xl border p-4 transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring",
        choice === value ? "border-brass bg-brass/5" : "hover:border-foreground/30",
      )}
    >
      <input type="radio" name="model-choice" value={value} checked={choice === value} onChange={() => setChoice(value)} className="sr-only" />
      <Icon aria-hidden className={cn("mt-0.5 size-5 shrink-0", choice === value ? "text-brass" : "text-muted-foreground")} />
      <span>
        <span className="block font-medium">{title}</span>
        <span className="mt-0.5 block text-sm text-muted-foreground">{body}</span>
      </span>
    </label>
  );

  return (
    <StepFrame
      title="Connect an AI model"
      description="The committee needs a model that can call tools and return JSON. Any OpenAI-compatible endpoint, Anthropic, or a local Ollama works."
      footer={
        choice === "own" ? (
          <Button className="h-10 px-5" onClick={() => onDone(true)}>
            Continue without a model
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">Connect and test a model to continue.</p>
        )
      }
    >
      <fieldset className="grid max-w-2xl gap-3 sm:grid-cols-2">
        <legend className="sr-only">How Herdr thinks</legend>
        {option("herdr", Bot, "Herdr runs its own committee", "Bring an API key or a local model.")}
        {option("own", Terminal, "I’ll use my own agent", "Claude Code, Codex or opencode on this machine does the thinking. Add a model later.")}
      </fieldset>
      {choice === "herdr" && (connection ? <RolePicker connection={connection} onSaved={() => onDone(false)} /> : <ConnectForm onConnected={setConnection} />)}
    </StepFrame>
  );
}
