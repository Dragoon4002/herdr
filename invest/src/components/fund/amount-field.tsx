import { useId } from "react";
import { formatUnits, parseUnits } from "viem";
import { formatAmount, sanitizeAmount } from "@/lib/format";
import { Input } from "@/components/ui/input";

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
  max: bigint; decimals: number; error?: string; disabled?: boolean;
};

export function AmountField({ label, unit, value, onChange, max, decimals, error, disabled }: Props) {
  const id = useId();
  return (
    <div>
      <div className="flex items-baseline justify-between gap-2">
        <label htmlFor={id} className="text-sm font-medium">{label}</label>
        <span className="num text-xs text-muted-foreground">
          Available {formatAmount(max, decimals)}{" "}
          <button type="button" disabled={disabled || max === 0n} onClick={() => onChange(formatUnits(max, decimals))} className="rounded px-1 font-medium text-brass-ink hover:underline disabled:opacity-40">
            Max
          </button>
        </span>
      </div>
      <div className="relative mt-1.5">
        <Input
          id={id}
          name={label}
          inputMode="decimal"
          autoComplete="off"
          placeholder="0.00"
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          aria-invalid={!!error}
          aria-describedby={error ? `${id}-err` : undefined}
          className="num h-12 bg-card pr-20 font-heading text-xl md:text-xl"
        />
        <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-sm font-medium text-muted-foreground">{unit}</span>
      </div>
      {error && <p id={`${id}-err`} className="mt-1.5 text-sm text-bear">{error}</p>}
    </div>
  );
}
