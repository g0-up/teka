import { HvSegmented, type HvSegmentedOption } from "@/components/hv";

import type { CollectionsGrouping } from "../types/collections-types";

export interface CollectionsViewToggleProps {
  value: CollectionsGrouping;
  onChange: (grouping: CollectionsGrouping) => void;
}

const options: readonly HvSegmentedOption<CollectionsGrouping>[] = [
  { value: "contact", label: "Theo phụ huynh" },
  { value: "class", label: "Theo lớp" },
];

/**
 * Switches how one month's collections are grouped. Both groupings share one
 * content area, so this is a mode switch (radio group), not a set of tabs.
 */
export function CollectionsViewToggle({ value, onChange }: CollectionsViewToggleProps) {
  return (
    <HvSegmented aria-label="Chế độ xem" options={options} value={value} onValueChange={onChange} />
  );
}
