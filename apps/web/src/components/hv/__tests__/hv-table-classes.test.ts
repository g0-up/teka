import { describe, expect, it } from "vitest";

import { hvTableClasses } from "@/components/hv";
import type { HvTableDensity } from "@/components/hv";

const HEAD_BASE =
  "whitespace-nowrap bg-cream-200 text-left text-[length:var(--text-2xs)] font-extrabold uppercase tracking-[0.4px] text-ink-500";
const CELL_BASE = "border-t border-line-100 align-middle";

const HEAD_DENSITY: Record<HvTableDensity, string> = {
  comfortable: "px-[18px] py-[10px]",
  compact: "px-1 py-[10px] first:pl-[18px] last:pr-[18px]",
};

const CELL_DENSITY: Record<HvTableDensity, string> = {
  comfortable: "px-[18px] py-[11px]",
  compact: "px-1 py-[11px] first:pl-[18px] last:pr-[18px]",
};

const DENSITIES: HvTableDensity[] = ["comfortable", "compact"];

describe("hvTableClasses", () => {
  it("defaults to comfortable, non-sticky cells", () => {
    expect(hvTableClasses.headCell()).toBe(`${HEAD_BASE} ${HEAD_DENSITY.comfortable}`);
    expect(hvTableClasses.cell()).toBe(`${CELL_BASE} ${CELL_DENSITY.comfortable}`);
  });

  it.each(
    DENSITIES.flatMap((density) => [true, false].map((sticky) => [density, sticky] as const)),
  )("builds the %s head cell (sticky: %s)", (density, sticky) => {
    const expected = [HEAD_BASE, HEAD_DENSITY[density], sticky ? "sticky top-0 z-10" : ""]
      .filter(Boolean)
      .join(" ");
    expect(hvTableClasses.headCell({ density, sticky })).toBe(expected);
  });

  it.each(DENSITIES)("builds the %s body cell", (density) => {
    expect(hvTableClasses.cell({ density })).toBe(`${CELL_BASE} ${CELL_DENSITY[density]}`);
  });

  it("uses the type token instead of a pixel font size", () => {
    expect(hvTableClasses.headCell()).not.toMatch(/text-\[[0-9.]+px\]/);
  });
});
