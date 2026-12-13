import * as React from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";

import type { Meta } from "@/lib/api/envelope";
import { PAGE_SIZES, type PageSize } from "@/lib/hooks/use-page-params";
import { cn } from "@/lib/utils";

import { HvButton } from "./hv-button";
import { HvSelect, type HvSelectOption } from "./hv-select";
import { pageWindow } from "./page-window";

const sizeOptions: HvSelectOption[] = PAGE_SIZES.map((size) => ({
  value: String(size),
  label: String(size),
}));

// The ends stay focusable at the first and last page: a natively disabled
// button would drop keyboard focus to the body the moment it is reached.
const endButtonClassName = "px-3 aria-disabled:cursor-not-allowed aria-disabled:opacity-50";

const pageButtonClassName = cn(
  "min-w-11 px-2 tabular-nums",
  "aria-[current=page]:border-mint-400 aria-[current=page]:bg-mint-50 aria-[current=page]:text-mint-700",
);

export interface HvPaginationProps {
  /** The `meta` block of the page on screen (server page or `paginateLocal`). */
  meta: Meta;
  onPageChange: (page: number) => void;
  onPerPageChange: (size: PageSize) => void;
  /** What the table lists, for the nav name "Phân trang {label}". */
  label: string;
  className?: string;
}

/**
 * Numbered pager under a paged table: "Hiển thị 21–40 / 134", Trước, page
 * numbers with ellipsis, Sau, and a 20/50/100 size select. It stays visible
 * for a single page so the size select remains reachable; it renders nothing
 * for an empty list, where the table's empty state speaks instead. Below `sm`
 * the numbers collapse to "Trang 3/7".
 */
export function HvPagination({
  meta,
  onPageChange,
  onPerPageChange,
  label,
  className,
}: HvPaginationProps) {
  const sizeLabelId = React.useId();
  if (meta.total <= 0) return null;

  const totalPages = Math.max(meta.total_pages, 1);
  const page = Math.min(Math.max(meta.page, 1), totalPages);
  const atFirst = page <= 1;
  const atLast = page >= totalPages;
  const first = (page - 1) * meta.per_page + 1;
  const last = Math.min(page * meta.per_page, meta.total);
  const size = (PAGE_SIZES as readonly number[]).includes(meta.per_page)
    ? String(meta.per_page)
    : String(PAGE_SIZES[0]);

  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-x-4 gap-y-2.5 px-4 py-3",
        className,
      )}
    >
      <p
        className="text-[length:var(--text-xs)] font-bold text-ink-500 tabular-nums"
        aria-live="polite"
      >
        Hiển thị {first}–{last} / {meta.total}
      </p>
      <nav aria-label={`Phân trang ${label}`} className="flex items-center gap-1.5">
        <HvButton
          variant="outline"
          size="sm"
          className={endButtonClassName}
          aria-disabled={atFirst || undefined}
          onClick={() => {
            if (!atFirst) onPageChange(page - 1);
          }}
          icon={<ChevronLeft aria-hidden="true" />}
        >
          Trước
        </HvButton>
        <ul className="hidden items-center gap-1.5 sm:flex">
          {pageWindow(page, totalPages).map((item) =>
            typeof item === "number" ? (
              <li key={item}>
                <HvButton
                  variant="outline"
                  size="sm"
                  className={pageButtonClassName}
                  aria-current={item === page ? "page" : undefined}
                  aria-label={`Trang ${item}`}
                  onClick={() => {
                    if (item !== page) onPageChange(item);
                  }}
                >
                  {item}
                </HvButton>
              </li>
            ) : (
              <li
                key={item}
                aria-hidden="true"
                className="min-w-6 text-center font-extrabold text-ink-400"
              >
                …
              </li>
            ),
          )}
        </ul>
        <span className="px-1 text-[length:var(--text-xs)] font-extrabold text-ink-700 tabular-nums sm:hidden">
          Trang {page}/{totalPages}
        </span>
        <HvButton
          variant="outline"
          size="sm"
          className={endButtonClassName}
          aria-disabled={atLast || undefined}
          onClick={() => {
            if (!atLast) onPageChange(page + 1);
          }}
          iconRight={<ChevronRight aria-hidden="true" />}
        >
          Sau
        </HvButton>
      </nav>
      <div className="flex items-center gap-2">
        <span id={sizeLabelId} className="text-[length:var(--text-xs)] font-bold text-ink-500">
          Số dòng
        </span>
        <HvSelect
          labelId={sizeLabelId}
          sheetTitle="Số dòng mỗi trang"
          options={sizeOptions}
          value={size}
          searchThreshold={Infinity}
          onValueChange={(value) => {
            const next = Number(value) as PageSize;
            if (next !== meta.per_page) onPerPageChange(next);
          }}
          className="w-[92px]"
          align="end"
        />
      </div>
    </div>
  );
}
