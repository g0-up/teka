import { useCallback, useEffect } from "react";
import { useSearchParams } from "react-router";

import type { Meta, Paginated } from "@/lib/api/envelope";

export const PAGE_SIZES = [20, 50, 100] as const;
export type PageSize = (typeof PAGE_SIZES)[number];
export const DEFAULT_PAGE_SIZE: PageSize = 20;

const PAGE_PARAM = "page";
const PER_PAGE_PARAM = "per_page";

/** A positive integer page; anything else (garbage, 0, negatives, 2.5) reads as page 1. */
export function parsePage(raw: string | null): number {
  if (raw === null || !/^\d+$/.test(raw)) return 1;
  const value = Number(raw);
  return Number.isSafeInteger(value) && value >= 1 ? value : 1;
}

/** One of `PAGE_SIZES`; any other value reads as the default size. */
export function parsePerPage(raw: string | null): PageSize {
  const value = Number(raw);
  return (PAGE_SIZES as readonly number[]).includes(value)
    ? (value as PageSize)
    : DEFAULT_PAGE_SIZE;
}

/**
 * Drops `page` so the list returns to page 1. Every filter or search setter on
 * a paged screen runs its next params through this inside the same
 * `setSearchParams` call, so no render ever fetches a stale page.
 */
export function withFirstPage(params: URLSearchParams): URLSearchParams {
  params.delete(PAGE_PARAM);
  return params;
}

export interface SetPageOptions {
  /** Replace the history entry instead of pushing one (the past-the-end clamp). */
  replace?: boolean;
}

export interface PageParams {
  page: number;
  perPage: PageSize;
  setPage: (page: number, options?: SetPageOptions) => void;
  /** Also returns to page 1, since the old page number means other rows. */
  setPerPage: (size: PageSize) => void;
}

/**
 * Page state of the one paged table on a route, kept in the URL as `page` and
 * `per_page` next to the screen's other params. Values at their default are
 * dropped, so an unpaged view keeps a clean URL. A page change pushes history
 * so Back returns to the previous page.
 */
export function usePageParams(): PageParams {
  const [searchParams, setSearchParams] = useSearchParams();
  const page = parsePage(searchParams.get(PAGE_PARAM));
  const perPage = parsePerPage(searchParams.get(PER_PAGE_PARAM));

  const setPage = useCallback(
    (next: number, options?: SetPageOptions) => {
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev);
          if (next <= 1) params.delete(PAGE_PARAM);
          else params.set(PAGE_PARAM, String(Math.floor(next)));
          return params;
        },
        { replace: options?.replace },
      );
    },
    [setSearchParams],
  );

  const setPerPage = useCallback(
    (size: PageSize) => {
      setSearchParams((prev) => {
        const params = withFirstPage(new URLSearchParams(prev));
        if (size === DEFAULT_PAGE_SIZE) params.delete(PER_PAGE_PARAM);
        else params.set(PER_PAGE_PARAM, String(size));
        return params;
      });
    },
    [setSearchParams],
  );

  return { page, perPage, setPage, setPerPage };
}

/**
 * Pulls a page that ran past the end back to the last page, for example after
 * deleting the only row of the last page. Reads `meta.page` rather than the
 * URL so a placeholder response from the previous page never triggers it.
 */
export function useClampPage(
  meta: Meta | undefined,
  setPage: (page: number, options?: SetPageOptions) => void,
): void {
  const page = meta?.page;
  const totalPages = meta?.total_pages;
  useEffect(() => {
    if (page === undefined || totalPages === undefined) return;
    if (totalPages > 0 && page > totalPages) setPage(totalPages, { replace: true });
  }, [page, totalPages, setPage]);
}

/**
 * Slices a payload that is already loaded in full into the same shape a
 * server page has, so `HvPagination` renders it unchanged. A page past the end
 * yields no items; pair it with `useClampPage`.
 */
export function paginateLocal<T>(items: readonly T[], page: number, perPage: number): Paginated<T> {
  const total = items.length;
  const start = (page - 1) * perPage;
  return {
    items: items.slice(start, start + perPage),
    meta: { page, per_page: perPage, total, total_pages: Math.ceil(total / perPage) },
  };
}
