"use client";

import { useEffect, useState } from "react";
import type { UseQueryResult } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

const CUSTOM = "__custom__";
const DEBOUNCE_MS = 300;

export function Field({ id, label, hint, wide, children }: { id: string; label: string; hint?: React.ReactNode; wide?: boolean; children: React.ReactNode }) {
  return (
    <div className={cn("space-y-1.5", wide && "sm:col-span-2")}>
      <Label htmlFor={id}>{label}</Label>
      {children}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

// Keystrokes in the key or URL field would otherwise hit the provider once per character.
export function useDebounced<T>(value: T): T {
  const [settled, setSettled] = useState(value);
  const raw = JSON.stringify(value);
  useEffect(() => {
    const t = setTimeout(() => setSettled(JSON.parse(raw) as T), DEBOUNCE_MS);
    return () => clearTimeout(t);
  }, [raw]);
  return settled;
}

function listHint(models: UseQueryResult<string[]>, hint?: string) {
  if (models.isFetching) return "Loading models…";
  if (models.isError) return `Couldn’t list models: ${errorMessage(models.error)}. Type the model id.`;
  return hint;
}

interface ModelFieldProps {
  id: string;
  label: string;
  hint?: string;
  wide?: boolean;
  value: string;
  onChange: (v: string) => void;
  models: UseQueryResult<string[]>;
}

export function ModelField({ id, label, hint, wide, value, onChange, models }: ModelFieldProps) {
  const [custom, setCustom] = useState(false);
  const list = models.data ?? [];
  if (custom || !list.length) {
    const back = list.length > 0 && (
      <Button type="button" variant="link" size="sm" className="h-auto p-0 text-xs" onClick={() => setCustom(false)}>
        Pick from the list
      </Button>
    );
    return (
      <Field id={id} label={label} wide={wide} hint={back || listHint(models, hint)}>
        <Input id={id} className="h-10 font-mono" value={value} onChange={(e) => onChange(e.target.value)} required />
      </Field>
    );
  }
  // An unlisted current value stays selectable so the form never holds a model the user can't see.
  const options = value && !list.includes(value) ? [value, ...list] : list;
  return (
    <Field id={id} label={label} wide={wide} hint={listHint(models, hint)}>
      <Select value={value} onValueChange={(v) => (v === CUSTOM ? setCustom(true) : onChange(v))}>
        <SelectTrigger id={id} className="h-10 w-full font-mono">
          <SelectValue placeholder="Pick a model" />
        </SelectTrigger>
        <SelectContent className="max-h-72">
          {options.map((m) => (
            <SelectItem key={m} value={m} className="font-mono">
              {m}
            </SelectItem>
          ))}
          <SelectItem value={CUSTOM}>Custom model id…</SelectItem>
        </SelectContent>
      </Select>
    </Field>
  );
}
