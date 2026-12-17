import { HvBadge, type HvBadgeVariant, HvSelect } from "@/components/hv";
import { useMediaQuery } from "@/lib/hooks/use-media-query";
import { cn } from "@/lib/utils";

import type { CollectionCycle } from "../schemas/collections-schemas";

export interface CycleNavProps {
  cycles: readonly CollectionCycle[];
  selectedId: string;
  onSelect: (cycleId: string) => void;
}

function cycleTitle(cycle: CollectionCycle): string {
  return `${cycle.class_name} · Đợt ${cycle.no}`;
}

function cycleFlag(cycle: CollectionCycle): { label: string; variant: HvBadgeVariant } | null {
  const { invoices } = cycle;
  const released = invoices.issued + invoices.partially_paid + invoices.paid;
  if (cycle.ending_soon) return { label: "Sắp hết đợt", variant: "warning" };
  if (cycle.running && cycle.passed === 0) return { label: "Chưa bắt đầu", variant: "neutral" };
  if (released > 0 && invoices.total_remaining <= 0 && invoices.draft === 0) {
    return { label: "Đủ", variant: "success" };
  }
  return null;
}

function cycleProgress(cycle: CollectionCycle): string {
  const { invoices } = cycle;
  const released = invoices.issued + invoices.partially_paid + invoices.paid;
  const parts = [`${invoices.paid}/${released} học sinh đã đóng`];
  if (invoices.draft > 0) parts.push(`${invoices.draft} phiếu nháp`);
  return parts.join(" · ");
}

/**
 * The cycles still collecting: wide screens list them beside the chosen
 * cycle, a phone gets one select above the cards.
 */
export function CycleNav({ cycles, selectedId, onSelect }: CycleNavProps) {
  const wide = useMediaQuery("(min-width: 768px)");

  if (!wide) {
    return (
      <HvSelect
        aria-label="Các đợt đang thu"
        sheetTitle="Các đợt đang thu"
        searchNoun="đợt"
        className="w-full"
        options={cycles.map((cycle) => ({
          value: cycle.id,
          label: cycleTitle(cycle),
          meta: `đã qua ${cycle.passed}/${cycle.session_count} buổi`,
        }))}
        value={selectedId}
        onValueChange={onSelect}
      />
    );
  }

  return (
    <nav aria-label="Các đợt đang thu" className="flex flex-col gap-2">
      <p className="text-[length:var(--text-xs)] font-bold tracking-wide text-ink-500 uppercase">
        Các đợt đang thu
      </p>
      <ul className="flex flex-col gap-2">
        {cycles.map((cycle) => {
          const selected = cycle.id === selectedId;
          const flag = cycleFlag(cycle);
          return (
            <li key={cycle.id}>
              <button
                type="button"
                aria-current={selected ? "true" : undefined}
                onClick={() => onSelect(cycle.id)}
                className={cn(
                  "flex w-full flex-col gap-1 rounded-[var(--radius-lg)] border-2 bg-white p-3 text-left transition-colors",
                  selected ? "border-mint-600 bg-mint-50" : "border-line-200 hover:border-mint-300",
                )}
              >
                <span className="flex flex-wrap items-center justify-between gap-1">
                  <span className="font-bold text-ink-900">{cycleTitle(cycle)}</span>
                  {flag ? (
                    <HvBadge variant={flag.variant} size="sm">
                      {flag.label}
                    </HvBadge>
                  ) : null}
                </span>
                <span className="text-[length:var(--text-xs)] text-ink-500">
                  đã qua {cycle.passed}/{cycle.session_count} buổi
                </span>
                <span className="text-[length:var(--text-xs)] text-ink-500">
                  {cycleProgress(cycle)}
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
