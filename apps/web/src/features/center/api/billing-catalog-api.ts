import { apiClient } from "@/lib/api/client";
import { parseArray, parseData } from "@/lib/api/envelope";
import { ApiError } from "@/lib/api/errors";

import {
  catalogItemSchema,
  type CatalogItem,
  type CreateCatalogItemInput,
  type UpdateCatalogItemInput,
} from "../schemas/billing-catalog-schemas";

/** Both lists in one call, ordered by kind then name (`billing.read`). */
export async function listBillingCatalog(): Promise<CatalogItem[]> {
  const res = await apiClient.get<unknown>("/billing-catalog");
  return parseArray(catalogItemSchema, res.data);
}

/** Owner only; a name already in the same list answers 409 `CATALOG_NAME_TAKEN`. */
export async function createCatalogItem(input: CreateCatalogItemInput): Promise<CatalogItem> {
  const res = await apiClient.post<unknown>("/billing-catalog", input);
  return parseData(catalogItemSchema, res.data);
}

/** Owner only; same rules as create, the kind stays as created. */
export async function updateCatalogItem(
  id: string,
  input: UpdateCatalogItemInput,
): Promise<CatalogItem> {
  const res = await apiClient.put<unknown>(`/billing-catalog/${id}`, input);
  return parseData(catalogItemSchema, res.data);
}

/**
 * Owner only, a soft delete. A 404 means the item is already gone (another
 * tab deleted it), which is the state the owner asked for, so it converges.
 */
export async function deleteCatalogItem(id: string): Promise<void> {
  try {
    await apiClient.delete(`/billing-catalog/${id}`);
  } catch (error) {
    if (error instanceof ApiError && error.code === "NOT_FOUND") {
      return;
    }
    throw error;
  }
}
