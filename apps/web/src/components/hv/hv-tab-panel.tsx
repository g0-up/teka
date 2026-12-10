import * as React from "react";

export interface HvTabPanelProps extends Omit<
  React.HTMLAttributes<HTMLDivElement>,
  "id" | "role" | "aria-labelledby"
> {
  /** The `idBase` passed to the `HvSegmented variant="tabs"` that controls this panel. */
  idBase: string;
  /** The selected tab's value; the panel takes that tab's id pair. */
  value: string;
}

/**
 * The panel half of `HvSegmented variant="tabs"`: a `role="tabpanel"` whose
 * id matches the selected tab's `aria-controls` (`{idBase}-panel-{value}`)
 * and which is named by that tab (`{idBase}-tab-{value}`). Render one panel
 * for the selected value; when several tabs share one content area, wrap
 * that area so every selection still points at a real panel.
 */
export function HvTabPanel({ idBase, value, ...rest }: HvTabPanelProps) {
  return (
    <div
      role="tabpanel"
      id={`${idBase}-panel-${value}`}
      aria-labelledby={`${idBase}-tab-${value}`}
      {...rest}
    />
  );
}
