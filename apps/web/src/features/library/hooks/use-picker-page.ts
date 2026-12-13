import { useState } from "react";

import { DEFAULT_PAGE_SIZE, type PageSize } from "@/lib/hooks/use-page-params";
import { useSearch } from "@/lib/hooks/use-search";

/**
 * Search and page state of a list picker inside a modal, which has no URL
 * to keep them in. A committed search or a new page size returns to page 1.
 */
export function usePickerPage() {
  const [page, setPage] = useState(1);
  const [perPage, setPerPageState] = useState<PageSize>(DEFAULT_PAGE_SIZE);
  const search = useSearch("", () => setPage(1));

  function setPerPage(size: PageSize) {
    setPerPageState(size);
    setPage(1);
  }

  return { search, page, perPage, setPage, setPerPage };
}
