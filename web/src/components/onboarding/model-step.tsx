"use client";

import { Bot, CheckCircle2, Terminal, XCircle } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";
import { useAddLlmConnection, useLlmConnections, useLlmModels, useLlmRoles, useSaveLlmRoles, useTestLlmConnection } from "@/lib/api/queries";
import type { LlmConnection, LlmConnectionInput, LlmModelsQuery, LlmType } from "@/lib/api/types";
import { cn } from "@/lib/utils";
import { Field, ModelField, useDebounced } from "./model-field";
import { FieldError, StepFrame } from "./step-frame";

export interface Preset {
  id: string;
  name: string;
  type: LlmType;
  base_url: string;
  model: string;
  extra: string;
  concurrency: number;
  needsKey: boolean;
}

export const PRESETS: Preset[] = [
  { id: "groq", name: "Groq", type: "openai", base_url: "https://api.groq.com/openai/v1", model: "qwen/qwen3.8-27b", extra: '{"reasoning_format":"hidden"}', concurrency: 3, needsKey: true },
  { id: "openai", name: "OpenAI", type: "openai", base_url: "https://api.openai.com/v1", model: "gpt-5-mini", extra: "", concurrency: 4, needsKey: true },
  { id: "openrouter", name: "OpenRouter", type: "openai", base_url: "https://openrouter.ai/api/v1", model: "qwen/qwen3-235b-a22b", extra: "", concurrency: 4, needsKey: true },
  { id: "anthropic", name: "Anthropic", type: "anthropic", base_url: "https://api.anthropic.com", model: "claude-sonnet-4-5", extra: "", concurrency: 4, needsKey: true },
  { id: "ollama", name: "Ollama", type: "openai", base_url: "http://ollama:11434/v1", model: "qwen3:14b", extra: "", concurrency: 1, needsKey: false },
];

export interface Connected {
  id: number;
  name: string;
  model: string;
}

function parseExtra(raw: string): Record<string, unknown> | undefined {
  if (!raw.trim()) return undefined;
  const parsed: unknown = JSON.parse(raw);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) throw new Error("Extra params must be a JSON object");
  return parsed as Record<string, unknown>;
}

function toInput(p: Preset, form: FormState): LlmConnectionInput {
  const budget = Number(form.budget);
  return {
    name: form.name,
    type: p.type,
    base_url: form.base_url,
    api_key: form.api_key,
    extra_params: parseExtra(form.extra),
    max_concurrency: Number(form.concurrency) || 1,
    ...(budget > 0 ? { daily_token_budget: budget } : {}),
  };
}

interface FormState {
  name: string;
  base_url: string;
  api_key: string;
  model: string;
  extra: string;
  concurrency: string;
  budget: string;
}

const fromPreset = (p: Preset): FormState => ({ name: p.name, base_url: p.base_url, api_key: "", model: p.model, extra: p.extra, concurrency: String(p.concurrency), budget: "" });

function PresetSelect({ value, onChange }: { value: string; onChange: (p: Preset) => void }) {
  return (
    <Field id="llm-provider" label="Provider">
      <Select value={value} onValueChange={(id) => onChange(PRESETS.find((p) => p.id === id)!)}>
        <SelectTrigger id="llm-provider" className="h-10 w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {PRESETS.map((p) => (
            <SelectItem key={p.id} value={p.id}>
              {p.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

function SavedKey({ conn, onReplace }: { conn: LlmConnection; onReplace: () => void }) {
  return (
    <div className="space-y-1.5 sm:col-span-2">
      <p className="text-sm leading-none font-medium">API key</p>
      <div className="flex items-center gap-3">
        <span className="font-mono text-sm">•••• saved</span>
        <Button type="button" variant="outline" size="sm" onClick={onReplace}>
          Replace key
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">Using the key stored for {conn.name}.</p>
    </div>
  );
}

function modelsQuery(preset: Preset, form: FormState, saved: LlmConnection | undefined): LlmModelsQuery | null {
  if (saved) return { connection_id: saved.id };
  if (preset.needsKey && !form.api_key) return null;
  return { type: preset.type, base_url: form.base_url, api_key: form.api_key };
}

export function ConnectForm({ onConnected }: { onConnected: (c: Connected) => void }) {
  const add = useAddLlmConnection();
  const connections = useLlmConnections();
  const [preset, setPreset] = useState(PRESETS[0]);
  const [form, setForm] = useState(() => fromPreset(PRESETS[0]));
  const [replacing, setReplacing] = useState(false);
  const [parseError, setParseError] = useState("");
  const set = (k: keyof FormState) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [k]: e.target.value }));
  const saved = replacing ? undefined : connections.data?.find((c) => c.has_key && c.type === preset.type && c.base_url === form.base_url);
  const models = useLlmModels(useDebounced(modelsQuery(preset, form, saved)));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (saved) return onConnected({ id: saved.id, name: saved.name, model: form.model });
    let input: LlmConnectionInput;
    try {
      input = toInput(preset, form);
    } catch (err) {
      return setParseError(errorMessage(err));
    }
    setParseError("");
    add.mutate(input, { onSuccess: ({ id }) => onConnected({ id, name: form.name, model: form.model }) });
  };

  return (
    <form onSubmit={submit} className="grid max-w-xl gap-4 sm:grid-cols-2">
      <PresetSelect
        value={preset.id}
        onChange={(p) => {
          setPreset(p);
          setForm(fromPreset(p));
          setReplacing(false);
        }}
      />
      <Field id="llm-name" label="Name">
        <Input id="llm-name" className="h-10" value={form.name} onChange={set("name")} required />
      </Field>
      <Field id="llm-url" label="Base URL" wide>
        <Input id="llm-url" type="url" className="h-10" value={form.base_url} onChange={set("base_url")} required />
      </Field>
      {saved && preset.needsKey && <SavedKey conn={saved} onReplace={() => setReplacing(true)} />}
      {!saved && preset.needsKey && (
        <Field id="llm-key" label="API key" hint="Stored encrypted in the vault, never shown again." wide>
          <Input id="llm-key" type="password" autoComplete="off" className="h-10" value={form.api_key} onChange={set("api_key")} required />
        </Field>
      )}
      <ModelField id="llm-model" label="Model" wide value={form.model} onChange={(model) => setForm((f) => ({ ...f, model }))} models={models} />
      <Field id="llm-extra" label="Extra params (JSON)" hint="Sent with every request, e.g. reasoning settings." wide>
        <Textarea id="llm-extra" className="font-mono" rows={2} value={form.extra} onChange={set("extra")} />
      </Field>
      <Field id="llm-concurrency" label="Max concurrent calls">
        <Input id="llm-concurrency" type="number" min={1} className="h-10" value={form.concurrency} onChange={set("concurrency")} />
      </Field>
      <Field id="llm-budget" label="Daily token budget" hint="Blank = 200,000 tokens a day.">
        <Input id="llm-budget" type="number" min={1} className="h-10" value={form.budget} onChange={set("budget")} />
      </Field>
      {(parseError || add.isError) && (
        <div className="sm:col-span-2">
          <FieldError id="llm-error">{parseError || errorMessage(add.error)}</FieldError>
        </div>
      )}
      <div className="sm:col-span-2">
        <Button type="submit" variant="outline" className="h-10" disabled={add.isPending}>
          {add.isPending ? "Connecting…" : saved ? "Use saved connection" : "Connect"}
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

// Unbound roles fall back to "default", so the deep model there covers the committee and the compiler.
export function RolePicker({ connection, onSaved }: { connection: Connected; onSaved: () => void }) {
  const test = useTestLlmConnection();
  const save = useSaveLlmRoles();
  const models = useLlmModels({ connection_id: connection.id });
  const [deep, setDeep] = useState(connection.model);
  const [quick, setQuick] = useState(connection.model);
  const result = test.data;
  const passed = !!result && result.tools && result.json;
  const bind = (role: "default" | "quick" | "chat", model: string) => ({ role, connection_id: connection.id, model });

  return (
    <div className="max-w-xl space-y-4 rounded-xl border p-4">
      <p className="text-sm">
        Pick models on <span className="">{connection.name}</span>.
      </p>
      <div className="grid gap-4 sm:grid-cols-2">
        <ModelField id="role-deep" label="Deep model" hint="Committee, debate and portfolio manager." value={deep} onChange={setDeep} models={models} />
        <ModelField id="role-quick" label="Quick model" hint="Chat replies, analysts, summaries." value={quick} onChange={setQuick} models={models} />
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" variant="outline" className="h-9" disabled={test.isPending} onClick={() => test.mutate({ id: connection.id, model: deep })}>
          {test.isPending ? "Testing…" : "Test tool calls and JSON"}
        </Button>
        {result && (
          <ul aria-label="Model test results" className="flex flex-wrap gap-x-4">
            <TestLine ok={result.tools} label="Tool call" />
            <TestLine ok={result.json} label="JSON output" />
          </ul>
        )}
        {result?.error && <FieldError id="test-error">{result.error}</FieldError>}
        {test.isError && <FieldError id="test-error">{errorMessage(test.error)}</FieldError>}
      </div>
      <Button
        type="button"
        className="h-10"
        disabled={!passed || save.isPending}
        onClick={() => save.mutate([bind("default", deep), bind("quick", quick), bind("chat", quick)], { onSuccess: onSaved })}
      >
        {save.isPending ? "Saving…" : "Use these models"}
      </Button>
      {!passed && <p className="text-xs text-muted-foreground">Run the test first. Models that fail either check can’t run the committee.</p>}
    </div>
  );
}

function ExistingModel({ onContinue }: { onContinue: () => void }) {
  const roles = useLlmRoles();
  const connections = useLlmConnections();
  const binding = roles.data?.find((r) => r.role === "default");
  const conn = connections.data?.find((c) => c.id === binding?.connection_id);
  if (!binding || !conn) return null;
  return (
    <div className="flex max-w-xl flex-wrap items-center justify-between gap-3 rounded-xl border border-bull/40 bg-bull/5 p-4">
      <p className="flex items-center gap-2 text-sm">
        <CheckCircle2 aria-hidden className="size-4 text-bull" /> {conn.name} · <span className="font-mono">{binding.model}</span> is connected
      </p>
      <Button className="h-9" onClick={onContinue}>
        Use it
      </Button>
    </div>
  );
}

export function ModelStep({ onDone }: { onDone: (ownAgent: boolean) => void }) {
  const [choice, setChoice] = useState<"herdr" | "own">("herdr");
  const [connection, setConnection] = useState<Connected | null>(null);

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
        <span className="block">{title}</span>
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
      {choice === "herdr" && <ExistingModel onContinue={() => onDone(false)} />}
      {choice === "herdr" && (connection ? <RolePicker connection={connection} onSaved={() => onDone(false)} /> : <ConnectForm onConnected={setConnection} />)}
    </StepFrame>
  );
}
