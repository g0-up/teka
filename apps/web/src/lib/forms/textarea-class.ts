import { cn } from "@/lib/utils";

/**
 * Multi-line twin of the `Input` primitive (`components/ui/input.tsx`), which
 * the ui kit does not ship: same border, radius, fill, type size, horizontal
 * padding, focus, disabled and invalid states, so a textarea sits flush with
 * the single-line fields beside it in a form.
 */
export const textareaClassName = cn(
  "min-h-20 w-full min-w-0 rounded-[14px] border-2 border-line-200 bg-white px-3 py-2.5 text-[14.5px] text-ink-700 transition-colors outline-none",
  "placeholder:text-ink-400",
  "focus-visible:border-mint-400 focus-visible:shadow-none",
  "disabled:pointer-events-none disabled:cursor-not-allowed disabled:bg-cream-200 disabled:text-ink-300",
  "aria-invalid:border-coral-400",
);
