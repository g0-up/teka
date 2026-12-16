import { keepPreviousData, skipToken, useQuery } from "@tanstack/react-query";

import { listCollectionPeriods, listOutstanding } from "../api/collections-api";
import type { ListOutstandingParams } from "../types/collections-types";
import { collectionsKeys } from "./use-collections";

/**
 * One page of invoices with money left. The previous page stays on screen
 * while a filter or page change loads, so the table never collapses.
 */
export function useOutstanding(params: ListOutstandingParams, enabled = true) {
  return useQuery({
    queryKey: collectionsKeys.outstanding(params),
    queryFn: enabled ? () => listOutstanding(params) : skipToken,
    placeholderData: keepPreviousData,
  });
}

/** The month periods the period filter offers, newest first. */
export function useCollectionPeriods(enabled = true) {
  return useQuery({
    queryKey: collectionsKeys.periods(),
    queryFn: enabled ? listCollectionPeriods : skipToken,
    staleTime: 5 * 60 * 1000,
  });
}
