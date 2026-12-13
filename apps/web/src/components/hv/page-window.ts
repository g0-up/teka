export type PageWindowItem = number | "ellipsis-start" | "ellipsis-end";

/**
 * The page buttons to show: first, last, and current ±1. A gap of one page is
 * filled with that page instead of an ellipsis, since "…" would hide nothing.
 */
export function pageWindow(current: number, totalPages: number): PageWindowItem[] {
  if (totalPages <= 0) return [];
  const anchors = new Set([1, totalPages, current - 1, current, current + 1]);
  const pages = [...anchors].filter((p) => p >= 1 && p <= totalPages).sort((a, b) => a - b);
  const out: PageWindowItem[] = [];
  pages.forEach((page, index) => {
    const prev = pages[index - 1];
    if (prev !== undefined) {
      if (page - prev === 2) out.push(prev + 1);
      else if (page - prev > 2) out.push(page < current ? "ellipsis-start" : "ellipsis-end");
    }
    out.push(page);
  });
  return out;
}
