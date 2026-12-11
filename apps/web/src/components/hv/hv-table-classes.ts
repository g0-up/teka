import { cva } from "class-variance-authority";

export type HvTableDensity = "comfortable" | "compact";

/**
 * Cell classes for the raw `<table>` markup that sits inside `HvTableScroll`.
 * A class builder rather than an `HvTable` component: tables keep their own
 * `thead`/`tbody`/`tr` structure and only share the cell look.
 *
 * - "comfortable" pads every cell 18px horizontally (most tables).
 * - "compact" packs columns tight and pads only the outer edges, for wide
 *   tables with many short columns (courses, learning paths, classes).
 *
 * Extra one-off classes (alignment, width) go through `cn(...)` at the call site.
 */
const headDensity = {
  comfortable: "px-[18px] py-[10px]",
  compact: "px-1 py-[10px] first:pl-[18px] last:pr-[18px]",
} satisfies Record<HvTableDensity, string>;

const cellDensity = {
  comfortable: "px-[18px] py-[11px]",
  compact: "px-1 py-[11px] first:pl-[18px] last:pr-[18px]",
} satisfies Record<HvTableDensity, string>;

export const hvTableClasses = {
  headCell: cva(
    "whitespace-nowrap bg-cream-200 text-left text-[length:var(--text-2xs)] font-extrabold uppercase tracking-[0.4px] text-ink-500",
    {
      variants: {
        density: headDensity,
        /** Pins the header row while a height-capped `HvTableScroll` scrolls. */
        sticky: {
          true: "sticky top-0 z-10",
          false: "",
        },
      },
      defaultVariants: { density: "comfortable", sticky: false },
    },
  ),
  cell: cva("border-t border-line-100 align-middle", {
    variants: {
      density: cellDensity,
    },
    defaultVariants: { density: "comfortable" },
  }),
};
