import { cn } from "@/lib/utils";

interface PickerClass {
  id: string;
  name: string;
}

interface ClassPickerPillsProps {
  classes: readonly PickerClass[];
  selectedId: string | null | undefined;
  onSelect: (classId: string) => void;
  /** Shown in place of the pills when `classes` is empty; omit while the list is still loading. */
  emptyLabel?: string;
}

/**
 * One pill tab per class. Unselected pills carry a border instead of a
 * shadow so they still read as buttons on the white filter card. An empty
 * list renders no tablist at all, since a tablist must own at least one tab.
 */
export function ClassPickerPills({
  classes,
  selectedId,
  onSelect,
  emptyLabel,
}: ClassPickerPillsProps) {
  if (classes.length === 0) {
    return emptyLabel ? <p className="text-[13px] font-bold text-ink-500">{emptyLabel}</p> : null;
  }
  return (
    <div role="tablist" aria-label="Lớp" className="flex flex-wrap items-center gap-2">
      {classes.map((klass) => {
        const selected = klass.id === selectedId;
        return (
          <button
            key={klass.id}
            type="button"
            role="tab"
            aria-selected={selected}
            onClick={() => onSelect(klass.id)}
            className={cn(
              // The shadow utility overrides the base :focus-visible
              // box-shadow ring, so the ring is re-added explicitly (same
              // trap HvButton guards against).
              "min-h-11 rounded-full border-2 px-[18px] font-display text-[14px] font-extrabold transition-[background-color,color,box-shadow] focus-visible:outline-none focus-visible:ring-4",
              selected
                ? "border-mint-400 bg-mint-400 text-on-brand shadow-press-mint"
                : "border-line-200 bg-white text-ink-500 hover:bg-cream-100",
            )}
          >
            {klass.name}
          </button>
        );
      })}
    </div>
  );
}
