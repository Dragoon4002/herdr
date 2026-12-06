"use client";

import { Loader2, Wand2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { PageHeader, Panel } from "@/components/herd/panel";
import { ErrorBlock } from "@/components/herd/query-state";
import { FieldError } from "@/components/onboarding/step-frame";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";
import { useBacktest, useCreateStrategy, useDraftStrategy, useRunBacktest, useValidateStrategy } from "@/lib/api/queries";
import type { StrategyDraft, ValidationError } from "@/lib/api/types";
import { parseSpecJson } from "@/lib/spec";
import { BacktestReport } from "./backtest-report";
import { SpecPreview } from "./spec-preview";

const EXAMPLE = "Buy HBAR when RSI drops under 30 and price is still above the 50-hour EMA. Sell when RSI passes 65, with a 3% stop.";
// on_bar gets a pandas frame of closed bars (columns ts,o,h,l,c,v) and returns one signal per bar.
const PYTHON_TEMPLATE = `def on_bar(history):
    delta = history["c"].diff()
    gain = delta.clip(lower=0).rolling(14).mean()
    loss = (-delta.clip(upper=0)).rolling(14).mean()
    rsi = (100 - 100 / (1 + gain / loss)).iloc[-1]
    if rsi < 30:
        return {"signal": "buy", "stop": 5, "reason": "RSI under 30"}
    if rsi > 70:
        return {"signal": "sell", "reason": "RSI over 70"}
    return {"signal": "hold"}
`;
const PYTHON_META = JSON.stringify({ assets: ["hHBAR"], venue: "saucerswap", timeframe: "1h", sizing: { type: "risk_pct", value: 1 } }, null, 2);
const DAY_MS = 86_400_000;
const DEFAULT_LOOKBACK_DAYS = 90;
const isoDay = (ms: number) => new Date(ms).toISOString().slice(0, 10);

function EnglishTab({ onDraft }: { onDraft: (d: StrategyDraft) => void }) {
  const draft = useDraftStrategy();
  const [text, setText] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    draft.mutate(text, { onSuccess: (res) => res.valid && onDraft(res.draft) });
  };
  const rejected = draft.data && !draft.data.valid ? draft.data : undefined;
  return (
    <form onSubmit={submit} className="space-y-3">
      <Label htmlFor="strategy-english">Describe the strategy</Label>
      <Textarea id="strategy-english" rows={4} value={text} onChange={(e) => setText(e.target.value)} placeholder={EXAMPLE} className="text-base" />
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" className="h-10" disabled={!text.trim() || draft.isPending}>
          {draft.isPending ? <Loader2 aria-hidden className="animate-spin" /> : <Wand2 aria-hidden />}
          {draft.isPending ? "Turning it into rules…" : "Turn into rules"}
        </Button>
        <button type="button" className="text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline" onClick={() => setText(EXAMPLE)}>
          Use an example
        </button>
      </div>
      {draft.isError && <FieldError id="draft-error">{errorMessage(draft.error)}</FieldError>}
      {rejected && (
        <div className="space-y-2">
          <p className="text-sm text-bear">These rules don&apos;t validate yet. Rephrase and try again.</p>
          <Errors errors={rejected.errors} />
          <pre className="max-h-60 overflow-auto rounded-lg border bg-muted/30 p-3 font-mono text-xs">{JSON.stringify(rejected.draft.spec, null, 2)}</pre>
        </div>
      )}
    </form>
  );
}

function CodeTab({ kind, onDraft }: { kind: "spec" | "python"; onDraft: (d: StrategyDraft) => void }) {
  const [text, setText] = useState(kind === "python" ? PYTHON_TEMPLATE : "");
  const [meta, setMeta] = useState(PYTHON_META);
  const [error, setError] = useState<string | null>(null);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const parsed = parseSpecJson(kind === "python" ? meta : text);
    if (!parsed.ok) return setError(parsed.error);
    setError(null);
    onDraft(kind === "python" ? { kind, spec: parsed.spec, source: text } : { kind, spec: parsed.spec });
  };
  const id = `strategy-${kind}`;
  return (
    <form onSubmit={submit} className="space-y-3">
      <Label htmlFor={id}>{kind === "python" ? "Python source (runs sandboxed)" : "Strategy spec JSON"}</Label>
      <Textarea id={id} rows={10} spellCheck={false} className="font-mono text-sm" value={text} onChange={(e) => setText(e.target.value)} aria-invalid={kind === "spec" && !!error} />
      {kind === "python" && (
        <>
          <Label htmlFor="strategy-python-meta">Assets, venue, timeframe and sizing (JSON)</Label>
          <Textarea id="strategy-python-meta" rows={6} spellCheck={false} className="font-mono text-sm" value={meta} onChange={(e) => setMeta(e.target.value)} aria-invalid={!!error} />
        </>
      )}
      {error && <FieldError id={`${id}-error`}>{error}</FieldError>}
      <Button type="submit" variant="outline" className="h-10" disabled={!text.trim()}>
        Use this
      </Button>
    </form>
  );
}

function Errors({ errors }: { errors: ValidationError[] }) {
  return (
    <ul role="alert" className="space-y-1 rounded-lg border border-bear/40 bg-bear/5 p-3 text-sm">
      {errors.map((e) => (
        <li key={e.path + e.message}>
          <span className="font-mono text-bear">{e.path}</span> {e.message}
        </li>
      ))}
    </ul>
  );
}

function BacktestStep({ draft }: { draft: StrategyDraft }) {
  const router = useRouter();
  const validate = useValidateStrategy();
  const run = useRunBacktest();
  const create = useCreateStrategy();
  const backtest = useBacktest(run.data?.id ?? null);
  const [from, setFrom] = useState(() => isoDay(Date.now() - DEFAULT_LOOKBACK_DAYS * DAY_MS));
  const [to, setTo] = useState(() => isoDay(Date.now()));
  const [name, setName] = useState(draft.kind === "spec" ? `${draft.spec.assets.join("/")} strategy` : "Python strategy");
  const report = backtest.data?.status === "done" ? backtest.data.report : undefined;

  const start = async (e: FormEvent) => {
    e.preventDefault();
    const result = await validate.mutateAsync(draft);
    // The API takes RFC 3339 instants; the date inputs give calendar days.
    if (result.valid) run.mutate({ strategy: draft, from: `${from}T00:00:00Z`, to: `${to}T23:59:59Z` });
  };

  const save = () =>
    create.mutate(
      { ...draft, name },
      {
        onSuccess: (s) => {
          toast.success(`${s.name} is running in paper.`);
          router.push("/strategies");
        },
      },
    );

  const running = validate.isPending || run.isPending || backtest.data?.status === "running";

  return (
    <Panel title="Backtest">
      <form onSubmit={start} className="flex flex-wrap items-end gap-3">
        <div className="space-y-1.5">
          <Label htmlFor="bt-from">From</Label>
          <Input id="bt-from" type="date" className="h-10" value={from} max={to} onChange={(e) => setFrom(e.target.value)} />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="bt-to">To</Label>
          <Input id="bt-to" type="date" className="h-10" value={to} min={from} onChange={(e) => setTo(e.target.value)} />
        </div>
        <Button type="submit" className="h-10" disabled={running}>
          {running && <Loader2 aria-hidden className="animate-spin" />}
          {running ? "Backtesting…" : report ? "Run again" : "Run backtest"}
        </Button>
      </form>
      <div className="mt-5" aria-live="polite" aria-busy={running}>
        {validate.data && !validate.data.valid && <Errors errors={validate.data.errors} />}
        {(validate.isError || run.isError) && <ErrorBlock label="the backtest" error={validate.error ?? run.error} />}
        {backtest.data?.status === "failed" && <p role="alert" className="text-sm text-bear">The backtest failed. Check the rules and try a shorter range.</p>}
        {report && <BacktestReport report={report} />}
      </div>
      {report && (
        <div className="mt-6 flex flex-wrap items-end gap-3 border-t pt-5">
          <div className="min-w-60 flex-1 space-y-1.5">
            <Label htmlFor="strategy-name">Name</Label>
            <Input id="strategy-name" className="h-10" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <Button className="h-10" disabled={!name.trim() || create.isPending} onClick={save}>
            {create.isPending ? "Starting…" : "Start in paper"}
          </Button>
          {create.isError && <FieldError id="create-error">{errorMessage(create.error)}</FieldError>}
        </div>
      )}
    </Panel>
  );
}

export function StrategyBuilder() {
  const [draft, setDraft] = useState<StrategyDraft | null>(null);
  return (
    <>
      <PageHeader title="New strategy" description="Say it in plain English, paste a spec, or write Python. You see the rules and a backtest before anything runs." />
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Panel title="Rules">
          <Tabs defaultValue="english" onValueChange={() => setDraft(null)}>
            <TabsList className="mb-4 h-10">
              <TabsTrigger value="english" className="px-3">
                Plain English
              </TabsTrigger>
              <TabsTrigger value="spec" className="px-3">
                JSON spec
              </TabsTrigger>
              <TabsTrigger value="python" className="px-3">
                Python
              </TabsTrigger>
            </TabsList>
            <TabsContent value="english">
              <EnglishTab onDraft={setDraft} />
            </TabsContent>
            <TabsContent value="spec">
              <CodeTab kind="spec" onDraft={setDraft} />
            </TabsContent>
            <TabsContent value="python">
              <CodeTab kind="python" onDraft={setDraft} />
            </TabsContent>
          </Tabs>
          {draft?.kind === "spec" && (
            <div className="mt-6 border-t pt-5">
              <h3 className="mb-4 text-sm font-normal text-muted-foreground">What Herdr understood</h3>
              <SpecPreview spec={draft.spec} />
            </div>
          )}
        </Panel>
        {draft ? (
          <BacktestStep key={JSON.stringify(draft)} draft={draft} />
        ) : (
          <div className="grid place-items-center rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground">
            <p className="max-w-xs">
              The backtest report appears here once the rules are set. Not sure where to start? See the{" "}
              <Link href="/strategies" className="text-brass hover:underline">
                strategies already running
              </Link>
              .
            </p>
          </div>
        )}
      </div>
    </>
  );
}
