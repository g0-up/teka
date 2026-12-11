import { HvSegmented, type HvSegmentedOption } from "@/components/hv";

import type { CollectionsView } from "../types/collections-types";

export interface CollectionsViewToggleProps {
  value: CollectionsView;
  onChange: (view: CollectionsView) => void;
}

const options: readonly HvSegmentedOption<CollectionsView>[] = [
  { value: "contact", label: "Theo phụ huynh" },
  { value: "class", label: "Theo lớp" },
];

/**
 * Switches how the same collections board is grouped. Both views share one
 * content area, so this is a mode switch (radio group), not a set of tabs.
 */
export function CollectionsViewToggle({ value, onChange }: CollectionsViewToggleProps) {
  return (
    <HvSegmented aria-label="Chế độ xem" options={options} value={value} onValueChange={onChange} />
  );
}
