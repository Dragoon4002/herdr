import { useId, type ReactNode } from "react";
import { formatUnits, parseUnits } from "viem";
import { formatAmount, sanitizeAmount } from "@/lib/format";

export type AmountCheck = { value: bigint; error?: string };

export function checkAmount(input: string, decimals: number, max: bigint, overMax: string): AmountCheck {
  if (input.trim() === "") return { value: 0n };
  const clean = sanitizeAmount(input, decimals);
  if (clean === null) return { value: 0n, error: `Enter a number with at most ${decimals} decimals.` };
  const value = parseUnits(clean, decimals);
  if (value === 0n) return { value, error: "Enter an amount above zero." };
  if (value > max) return { value, error: overMax };
  return { value };
}

type Props = {
  label: string; unit: string; value: string; onChange: (v: string) => void;
  max: bigint; decimals: number; error?: string; disabled?: boolean; hint?: ReactNode; icon?: ReactNode;
};

// Ghost TokenInput look: muted well, large figure, token pill on the right.
export function AmountField({ label, unit, value, onChange, max, decimals, error, disabled, hint, icon }: Props) {
  const id = useId();
  return (
    <div>
      <div className="rounded-xl border border-white/10 bg-background/60 px-5 py-4 transition-colors focus-within:border-white/25 focus-within:ring-2 focus-within:ring-ring/60">
        <div className="mb-3 flex items-baseline justify-between gap-2 text-sm text-muted-foreground">
          <label htmlFor={id}>{label}</label>
          <span className="num text-xs">
            Available {formatAmount(max, decimals)}
            <button type="button" disabled={disabled || max === 0n} onClick={() => onChange(formatUnits(max, decimals))} className="ml-1.5 rounded-full px-1.5 font-medium text-primary hover:underline disabled:opacity-40">
              Max
            </button>
          </span>
        </div>
        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0 flex-1">
            <input
              id={id}
              name={label}
              inputMode="decimal"
              autoComplete="off"
              placeholder="0"
              value={value}
              disabled={disabled}
              onChange={(e) => onChange(e.target.value)}
              aria-invalid={!!error}
              aria-describedby={error ? `${id}-err` : undefined}
              className="num w-full bg-transparent text-3xl font-medium text-foreground outline-none placeholder:text-muted-foreground/60 disabled:opacity-60"
            />
            {hint && <div className="num mt-1.5 text-xs text-muted-foreground">{hint}</div>}
          </div>
          <span className="flex shrink-0 items-center gap-2 rounded-full border border-border bg-background/60 px-3.5 py-2">
            {icon ?? <span aria-hidden="true" className="size-5 rounded-full bg-gradient-to-br from-emerald-500 to-teal-400" />}
            <span className="text-base font-medium text-foreground">{unit}</span>
          </span>
        </div>
      </div>
      {error && <p id={`${id}-err`} role="alert" className="mt-2 text-sm text-bear">{error}</p>}
    </div>
  );
}
