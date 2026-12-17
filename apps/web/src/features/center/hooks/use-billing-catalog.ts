import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  createCatalogItem,
  deleteCatalogItem,
  listBillingCatalog,
  updateCatalogItem,
} from "../api/billing-catalog-api";
import type { UpdateCatalogItemInput } from "../schemas/billing-catalog-schemas";

/**
 * `all` is the prefix every catalog read sits under, in any feature, so one
 * invalidation after a write refreshes every list that shows the catalog.
 */
export const billingCatalogKeys = {
  all: ["billing-catalog"] as const,
  list: () => [...billingCatalogKeys.all, "list"] as const,
};

/** Both lists, ordered by kind then name; split by `kind` at the call site. */
export function useBillingCatalog() {
  return useQuery({ queryKey: billingCatalogKeys.list(), queryFn: listBillingCatalog });
}

// Every write refetches on settle, success or not: a 409 or 404 means the
// cached list is behind the server (another tab added or deleted an item).
function useInvalidateCatalog() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: billingCatalogKeys.all });
}

export function useCreateCatalogItem() {
  const invalidate = useInvalidateCatalog();
  return useMutation({ mutationFn: createCatalogItem, onSettled: invalidate });
}

export function useUpdateCatalogItem() {
  const invalidate = useInvalidateCatalog();
  return useMutation({
    mutationFn: ({ id, input }: { id: string; input: UpdateCatalogItemInput }) =>
      updateCatalogItem(id, input),
    onSettled: invalidate,
  });
}

export function useDeleteCatalogItem() {
  const invalidate = useInvalidateCatalog();
  return useMutation({ mutationFn: deleteCatalogItem, onSettled: invalidate });
}
