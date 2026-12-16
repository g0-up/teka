import { cn } from "@/lib/utils";

const INVOICE_STEPS = ["Soạn phiếu", "Kiểm tra tin nhắn", "Phát hành và gửi"] as const;

export type InvoiceStep = 0 | 1 | 2;

/** The draft's three steps; the current one is `aria-current="step"`. */
export function InvoiceStepper({ current }: { current: InvoiceStep }) {
  return (
    <ol aria-label="Các bước phát hành phiếu" className="flex flex-wrap gap-2">
      {INVOICE_STEPS.map((label, index) => {
        const state = index < current ? "done" : index === current ? "current" : "next";
        return (
          <li
            key={label}
            aria-current={state === "current" ? "step" : undefined}
            className={cn(
              "flex items-center gap-2 rounded-full px-3 py-1.5 text-[length:var(--text-xs)] font-extrabold",
              state === "current" && "bg-mint-400 text-on-brand",
              state === "done" && "bg-mint-50 text-mint-700",
              state === "next" && "bg-cream-200 text-ink-500",
            )}
          >
            <span aria-hidden="true">{index + 1}</span>
            {label}
          </li>
        );
      })}
    </ol>
  );
}
