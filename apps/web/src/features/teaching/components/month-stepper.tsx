import { HvButton, HvIcon } from "@/components/hv";
import { shiftMonth } from "@/lib/utils";

interface MonthStepperProps {
  /** "YYYY-MM". */
  month: string;
  onChange: (month: string) => void;
}

/** Square 44px icon target, the kit's minimum for a standalone control. */
const arrowClassName = "w-11 shrink-0 px-0";

/**
 * "‹ Tháng 9/2026 ›" — the toolbar's month control, mirrored in `?month=`.
 * One white card with the two arrows inside it, so it sits beside the class
 * picker as a peer control rather than as two loose buttons.
 */
export function MonthStepper({ month, onChange }: MonthStepperProps) {
  const [year = "", monthNumber = ""] = month.split("-");
  return (
    <div className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-md)] bg-white p-1 shadow-soft-sm">
      <HvButton
        variant="outline"
        size="sm"
        aria-label="Tháng trước"
        onClick={() => onChange(shiftMonth(month, -1))}
        className={arrowClassName}
      >
        <HvIcon name="chevron-left" size={18} />
      </HvButton>
      <span className="min-w-[120px] text-center font-display text-[length:var(--text-body-sm)] font-extrabold text-ink-900 tabular-nums">
        Tháng {Number(monthNumber)}/{year}
      </span>
      <HvButton
        variant="outline"
        size="sm"
        aria-label="Tháng sau"
        onClick={() => onChange(shiftMonth(month, 1))}
        className={arrowClassName}
      >
        <HvIcon name="chevron-right" size={18} />
      </HvButton>
    </div>
  );
}
