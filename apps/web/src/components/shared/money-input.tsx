import { useState, type ComponentProps } from "react";

import { Input } from "@/components/ui/input";
import { cn, formatMoney, formatMoneyDigits, parseMoney } from "@/lib/utils";

export interface MoneyInputProps extends Omit<
  ComponentProps<"input">,
  "value" | "defaultValue" | "onChange" | "step" | "type"
> {
  /** Whole đồng; 0 means "not entered yet" and renders an empty field. */
  value: number;
  onChange: (value: number) => void;
  /** When set, −/+ buttons beside the field move the amount by this many đồng. */
  step?: number;
}

const stepButtonClassName =
  "flex h-10 w-10 shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-line-200 bg-white font-display text-[length:var(--text-md)] font-bold text-ink-500 hover:bg-cream-100 disabled:cursor-not-allowed disabled:opacity-50";

/**
 * Plain integer đồng input (`docs/schema_design.sql:24` — BIGINT, never a
 * float). Typing stays raw digits so the cursor never jumps; on blur the
 * field reformats with thousands separators, and a live preview line under
 * the field always shows `formatMoney(value)` so a teacher who means
 * "150.000" but typed "150" sees the mistake before saving. The grouped
 * display is derived at render time from `value`/`focused` rather than
 * mirrored into effect-synced state, so an externally driven `value` change
 * (e.g. `form.reset`) is picked up without a render-then-effect round trip.
 */
export function MoneyInput({
  value,
  onChange,
  step,
  disabled,
  className,
  onFocus,
  onBlur,
  ...rest
}: MoneyInputProps) {
  const [focused, setFocused] = useState(false);
  const [rawDigits, setRawDigits] = useState("");
  const display = focused ? rawDigits : value > 0 ? formatMoneyDigits(value) : "";

  const input = (
    <Input
      {...rest}
      inputMode="numeric"
      disabled={disabled}
      className={cn(step !== undefined && "h-10 text-center", className)}
      value={display}
      onFocus={(event) => {
        setRawDigits(value > 0 ? String(value) : "");
        setFocused(true);
        onFocus?.(event);
      }}
      onChange={(event) => {
        const raw = event.target.value.replace(/[^\d]/g, "");
        setRawDigits(raw);
        onChange(parseMoney(raw));
      }}
      onBlur={(event) => {
        setFocused(false);
        onBlur?.(event);
      }}
    />
  );

  return (
    <div>
      {step === undefined ? (
        input
      ) : (
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-label={`Giảm ${formatMoneyDigits(step)} đồng`}
            disabled={disabled}
            onClick={() => onChange(Math.max(0, value - step))}
            className={stepButtonClassName}
          >
            −
          </button>
          {input}
          <button
            type="button"
            aria-label={`Tăng ${formatMoneyDigits(step)} đồng`}
            disabled={disabled}
            onClick={() => onChange(value + step)}
            className={stepButtonClassName}
          >
            +
          </button>
        </div>
      )}
      <p className="mt-1 text-[length:var(--text-xs)] text-ink-500">{formatMoney(value)}</p>
    </div>
  );
}
