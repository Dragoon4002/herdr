"use client";

import { Activity, Check, Cloud, Cpu, Laptop, PowerOff, Zap, type LucideIcon } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";
import { FieldError } from "@/components/onboarding/step-frame";
import { QueryState } from "@/components/herd/query-state";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useStored } from "@/hooks/use-stored";
import { errorMessage } from "@/lib/api/client";
import { useForecastSettings, useSaveForecastSettings, useTestForecast } from "@/lib/api/queries";
import type { ForecastBackend, ForecastPreset, ForecastSettings } from "@/lib/api/types";
import { DEFAULT_WATCHLIST, PREF } from "@/lib/prefs";
import { cn } from "@/lib/utils";

interface BackendOption {
  id: ForecastBackend;
  name: string;
  icon: LucideIcon;
  blurb: string;
  setup?: string;
  url?: string;
}

export const BACKENDS: BackendOption[] = [
  { id: "builtin_cpu", name: "Built-in, CPU", icon: Cpu, blurb: "Runs in the forecast container. Works everywhere, slowest.", setup: "docker compose up", url: "http://forecast:8090" },
  { id: "builtin_gpu", name: "Built-in, NVIDIA GPU", icon: Zap, blurb: "Same container with CUDA. Needs the NVIDIA Container Toolkit.", setup: "docker compose --profile gpu up", url: "http://forecast:8090" },
  { id: "native", name: "On this machine", icon: Laptop, blurb: "Runs outside Docker so it can use the Mac GPU (MPS) or local CUDA.", setup: "make forecast-native", url: "http://host.docker.internal:8090" },
  { id: "remote", name: "Remote GPU server", icon: Cloud, blurb: "Another box runs Kronos. Reach it privately, for example over Tailscale.", setup: "FORECAST_API_TOKEN=… make forecast-native  # on the GPU box" },
  { id: "off", name: "Off", icon: PowerOff, blurb: "No forecasts. Stops fall back to 2× ATR and the forecast filter is disabled." },
];

export const PRESETS: Record<Exclude<ForecastPreset, "custom">, { name: string; paths: number; max_context: number; note: string }> = {
  fast: { name: "Fast", paths: 20, max_context: 128, note: "Quick and rough" },
  balanced: { name: "Balanced", paths: 30, max_context: 256, note: "The default" },
  precise: { name: "Precise", paths: 100, max_context: 512, note: "Tighter bands, much slower" },
};

const PATHS_RANGE = { min: 10, max: 200, step: 10 };
const CONTEXT_RANGE = { min: 64, max: 512, step: 32 };

// Rough relative cost: sampling scales with paths, attention with context length.
export function precisionScore(paths: number, context: number) {
  const p = (paths - PATHS_RANGE.min) / (PATHS_RANGE.max - PATHS_RANGE.min);
  const c = (context - CONTEXT_RANGE.min) / (CONTEXT_RANGE.max - CONTEXT_RANGE.min);
  return Math.round((0.6 * p + 0.4 * c) * 100);
}

function TradeOff({ paths, context }: { paths: number; context: number }) {
  const score = precisionScore(paths, context);
  return (
    <div aria-label={`Speed versus precision: ${score} out of 100 toward precision`} className="space-y-1.5">
      <div className="flex justify-between text-xs text-muted-foreground">
        <span>Faster</span>
        <span>More precise</span>
      </div>
      <div className="relative h-1.5 rounded-full bg-gradient-to-r from-bull/50 via-brass/50 to-bear/50">
        <span className="absolute top-1/2 size-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-background bg-foreground transition-[left]" style={{ left: `${score}%` }} />
      </div>
    </div>
  );
}

function Slider({ id, label, value, range, onChange, suffix }: { id: string; label: string; value: number; range: typeof PATHS_RANGE; onChange: (n: number) => void; suffix: string }) {
  return (
    <div className="space-y-1.5">
      <div className="flex justify-between">
        <Label htmlFor={id}>{label}</Label>
        <output htmlFor={id} className="num text-sm font-medium">
          {value} {suffix}
        </output>
      </div>
      <input id={id} type="range" {...range} value={value} onChange={(e) => onChange(Number(e.target.value))} className="w-full accent-[var(--brass)]" />
    </div>
  );
}

function TestResult() {
  const test = useTestForecast();
  return (
    <div className="flex flex-wrap items-center gap-3">
      <Button type="button" variant="outline" className="h-9" disabled={test.isPending} onClick={() => test.mutate()}>
        <Activity aria-hidden /> {test.isPending ? "Running a forecast…" : "Test saved settings"}
      </Button>
      <div role="status" aria-live="polite" className="text-sm">
        {test.data && (
          <span className="flex flex-wrap gap-x-4 gap-y-1">
            <span className="flex items-center gap-1 text-bull">
              <Check aria-hidden className="size-4" /> Reachable
            </span>
            <span>
              Device <span className="font-mono">{test.data.device}</span>
            </span>
            <span className="num">{(test.data.latency_ms / 1000).toFixed(1)} s</span>
            <span className="num">p(up) {Math.round(test.data.p_up * 100)}%</span>
          </span>
        )}
        {test.isError && <span className="text-bear">{errorMessage(test.error)}</span>}
      </div>
    </div>
  );
}

function Form({ initial, onSaved, submitLabel }: { initial: ForecastSettings; onSaved?: () => void; submitLabel: string }) {
  const save = useSaveForecastSettings();
  const [watchlist] = useStored(PREF.watchlist, DEFAULT_WATCHLIST);
  const [s, setS] = useState(initial);
  const [token, setToken] = useState("");
  const backend = BACKENDS.find((b) => b.id === s.backend)!;
  const set = (patch: Partial<ForecastSettings>) => setS((prev) => ({ ...prev, ...patch }));
  const pickBackend = (b: BackendOption) => set({ backend: b.id, url: b.url ?? (s.backend === "remote" ? s.url : "") });
  const pickPreset = (p: ForecastPreset) => set(p === "custom" ? { preset: p } : { preset: p, paths: PRESETS[p].paths, max_context: PRESETS[p].max_context });
  const toggleAsset = (a: string) => set({ watchlist: s.watchlist.includes(a) ? s.watchlist.filter((x) => x !== a) : [...s.watchlist, a] });
  const choices = [...new Set([...watchlist, ...s.watchlist])];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate({ ...s, token: token || undefined }, {
      onSuccess: () => {
        toast.success("Forecast settings saved.");
        onSaved?.();
      },
    });
  };

  return (
    <form onSubmit={submit} className="space-y-7">
      <fieldset>
        <legend className="mb-3 font-medium">Where Kronos runs</legend>
        <div className="grid gap-2.5 sm:grid-cols-2 xl:grid-cols-3">
          {BACKENDS.map((b) => (
            <label
              key={b.id}
              className={cn(
                "flex cursor-pointer gap-3 rounded-xl border p-3.5 transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring",
                s.backend === b.id ? "border-brass bg-brass/5" : "hover:border-foreground/30",
              )}
            >
              <input type="radio" name="forecast-backend" className="sr-only" checked={s.backend === b.id} onChange={() => pickBackend(b)} />
              <b.icon aria-hidden className={cn("mt-0.5 size-5 shrink-0", s.backend === b.id ? "text-brass" : "text-muted-foreground")} />
              <span className="min-w-0">
                <span className="block font-medium">{b.name}</span>
                <span className="mt-0.5 block text-sm text-muted-foreground">{b.blurb}</span>
              </span>
            </label>
          ))}
        </div>
        {backend.setup && (
          <p className="mt-3 text-sm text-muted-foreground">
            Start it with <code className="rounded bg-raised px-1.5 py-0.5 font-mono text-foreground">{backend.setup}</code>
          </p>
        )}
      </fieldset>

      {s.backend === "remote" && (
        <div className="grid max-w-2xl gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor="forecast-url">Server URL</Label>
            <Input id="forecast-url" type="url" className="h-10" placeholder="http://gpu-box.tailnet:8090" value={s.url} onChange={(e) => set({ url: e.target.value })} required />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="forecast-token">Bearer token</Label>
            <Input
              id="forecast-token"
              type="password"
              autoComplete="off"
              className="h-10"
              placeholder={s.token_set ? "Saved. Type to replace." : "FORECAST_API_TOKEN on that box"}
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          </div>
        </div>
      )}

      {s.backend !== "off" && (
        <>
          <fieldset className="max-w-2xl space-y-4">
            <legend className="mb-3 font-medium">Speed or precision</legend>
            <div role="radiogroup" aria-label="Preset" className="flex flex-wrap gap-2">
              {(["fast", "balanced", "precise", "custom"] as const).map((p) => (
                <button
                  key={p}
                  type="button"
                  role="radio"
                  aria-checked={s.preset === p}
                  onClick={() => pickPreset(p)}
                  className={cn("rounded-lg border px-3.5 py-2 text-left text-sm transition-colors", s.preset === p ? "border-brass bg-brass/10" : "hover:border-foreground/30")}
                >
                  <span className="block font-medium">{p === "custom" ? "Custom" : PRESETS[p].name}</span>
                  <span className="block text-xs text-muted-foreground">{p === "custom" ? "Set your own" : `${PRESETS[p].paths} paths, ${PRESETS[p].max_context} candles`}</span>
                </button>
              ))}
            </div>
            <TradeOff paths={s.paths} context={s.max_context} />
            {s.preset === "custom" && (
              <div className="grid gap-4 sm:grid-cols-2">
                <Slider id="forecast-paths" label="Sample paths" suffix="paths" value={s.paths} range={PATHS_RANGE} onChange={(paths) => set({ paths })} />
                <Slider id="forecast-context" label="Candles of context" suffix="candles" value={s.max_context} range={CONTEXT_RANGE} onChange={(max_context) => set({ max_context })} />
              </div>
            )}
          </fieldset>

          <fieldset>
            <legend className="mb-1 font-medium">Precompute for</legend>
            <p className="mb-3 text-sm text-muted-foreground">These assets get a fresh forecast on every new candle, so answers are instant.</p>
            <div className="flex flex-wrap gap-2">
              {choices.map((a) => (
                <button
                  key={a}
                  type="button"
                  aria-pressed={s.watchlist.includes(a)}
                  onClick={() => toggleAsset(a)}
                  className={cn("inline-flex items-center gap-1 rounded-full border px-3 py-1 text-sm", s.watchlist.includes(a) ? "border-brass bg-brass/10 text-brass" : "text-muted-foreground hover:border-foreground/30")}
                >
                  {s.watchlist.includes(a) && <Check aria-hidden className="size-3.5" />}
                  {a}
                </button>
              ))}
            </div>
          </fieldset>
        </>
      )}

      {save.isError && <FieldError id="forecast-error">{errorMessage(save.error)}</FieldError>}
      <div className="flex flex-wrap items-center gap-3 border-t pt-5">
        <Button type="submit" className="h-10 px-5" disabled={save.isPending}>
          {save.isPending ? "Saving…" : submitLabel}
        </Button>
        <TestResult />
      </div>
    </form>
  );
}

export function ForecastForm({ onSaved, submitLabel = "Save forecast settings" }: { onSaved?: () => void; submitLabel?: string }) {
  const settings = useForecastSettings();
  return (
    <QueryState query={settings} label="forecast settings">
      {(data) => <Form initial={data} onSaved={onSaved} submitLabel={submitLabel} />}
    </QueryState>
  );
}
