import { useState } from "react";

import { useSearch } from "./use-search";

export type BankStatusFilter = "all" | "active" | "inactive";

function toActiveParam(filter: BankStatusFilter): boolean | undefined {
  if (filter === "all") return undefined;
  return filter === "active";
}

/**
 * Search text plus the Tất cả / Hoạt động / Ngừng filter shared by the content
 * banks, and the list params they translate to.
 */
export function useBankFilters(initialQuery = "") {
  const search = useSearch(initialQuery);
  const [statusFilter, setStatusFilter] = useState<BankStatusFilter>("all");
  return {
    search,
    statusFilter,
    setStatusFilter,
    params: { q: search.q || undefined, active: toActiveParam(statusFilter) },
  };
}

export type BankFilters = ReturnType<typeof useBankFilters>;
