import { useId } from "react";

import { HvSelect } from "@/components/hv";

interface PickerClass {
  id: string;
  name: string;
}

interface ClassPickerSelectProps {
  classes: readonly PickerClass[];
  selectedId: string | null | undefined;
  /** Also called when the current class is picked again; callers must be idempotent. */
  onSelect: (classId: string) => void;
  /** Shown in place of the select when `classes` is empty; omit while the list is still loading. */
  emptyLabel?: string;
}

/**
 * Single-class picker over a possibly long, filtered class list. The trigger
 * is named "Lớp {class}" through a screen-reader label, and the filter box
 * appears once the list outgrows `HvSelect`'s default threshold. A selected
 * id missing from `classes` (filtered out, or a stale link) shows the
 * placeholder rather than a name the list cannot offer.
 */
export function ClassPickerSelect({
  classes,
  selectedId,
  onSelect,
  emptyLabel,
}: ClassPickerSelectProps) {
  const labelId = useId();

  if (classes.length === 0) {
    return emptyLabel ? (
      <p className="text-[length:var(--text-xs)] font-bold text-ink-500">{emptyLabel}</p>
    ) : null;
  }

  const options = classes.map((klass) => ({ value: klass.id, label: klass.name }));
  const value = selectedId && classes.some((klass) => klass.id === selectedId) ? selectedId : "";

  return (
    <>
      <span id={labelId} className="sr-only">
        Lớp
      </span>
      <HvSelect
        options={options}
        value={value}
        onValueChange={onSelect}
        sheetTitle="Chọn lớp"
        searchNoun="lớp"
        placeholder="Chọn lớp"
        labelId={labelId}
        className="w-full sm:w-auto sm:min-w-[260px] sm:max-w-full sm:self-start"
      />
    </>
  );
}
