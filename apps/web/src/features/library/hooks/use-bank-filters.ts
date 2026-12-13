import { useSearchParams } from "react-router";
import { z } from "zod";

import { usePageParams, withFirstPage } from "@/lib/hooks/use-page-params";
import { useSearch } from "@/lib/hooks/use-search";

const bankStatusFilterSchema = z.enum(["all", "active", "inactive"]).catch("all");

export type BankStatusFilter = z.infer<typeof bankStatusFilterSchema>;

function toActiveParam(filter: BankStatusFilter): boolean | undefined {
  if (filter === "all") return undefined;
  return filter === "active";
}

/**
 * Search text plus the Tất cả / Hoạt động / Ngừng filter shared by the content
 * banks, the page on screen, and the list params they translate to. All of
 * them live in the URL (`q`, `status`, `page`, `per_page`), so a reload or
 * Back restores the same list; a filter or a committed search returns the
 * table to page 1 in the same URL write. A `?q=` link lands with the search
 * already filled.
 */
export function useBankFilters() {
  const [searchParams, setSearchParams] = useSearchParams();
  const pageParams = usePageParams();
  const { page, perPage } = pageParams;
  const statusFilter = bankStatusFilterSchema.parse(searchParams.get("status") ?? undefined);

  function writeFilter(key: "q" | "status", value: string | undefined) {
    setSearchParams(
      (prev) => {
        const params = withFirstPage(new URLSearchParams(prev));
        if (value) {
          params.set(key, value);
        } else {
          params.delete(key);
        }
        return params;
      },
      { replace: true },
    );
  }

  const search = useSearch(searchParams.get("q") ?? "", (q) => writeFilter("q", q || undefined));

  function setStatusFilter(next: BankStatusFilter) {
    if (next === statusFilter) return;
    writeFilter("status", next === "all" ? undefined : next);
  }

  return {
    search,
    statusFilter,
    setStatusFilter,
    pageParams,
    params: {
      q: search.q || undefined,
      active: toActiveParam(statusFilter),
      page,
      per_page: perPage,
    },
  };
}

export type BankFilters = ReturnType<typeof useBankFilters>;
