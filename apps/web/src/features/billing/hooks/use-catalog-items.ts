import { useQuery } from "@tanstack/react-query";

import { getChargeCatalog } from "../api/invoice-api";

/**
 * Kept under the Danh mục thu page's `["billing-catalog", "list"]` prefix, so a
 * catalog edit there also refreshes the quick-add chips here.
 */
export const chargeCatalogKey = ["billing-catalog", "list", "other_charge"] as const;

/** The center's other-charge catalog, read-only: the invoice page's quick-add chips. */
export function useChargeCatalog(enabled: boolean) {
  return useQuery({
    queryKey: chargeCatalogKey,
    queryFn: getChargeCatalog,
    enabled,
    staleTime: 60_000,
  });
}
