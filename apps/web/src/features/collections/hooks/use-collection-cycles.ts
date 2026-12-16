import { skipToken, useQuery } from "@tanstack/react-query";

import { listCollectionCycles } from "../api/collections-api";
import type { CollectionCycle } from "../schemas/collections-schemas";
import { collectionsKeys } from "./use-collections";

/**
 * Cycles with money still to collect plus each class's running cycle.
 * `enabled` is the cycle gate (owner or `billing.view_all`): anyone else
 * would only get a 404, so the request is never sent for them.
 */
export function useCollectionCycles(enabled: boolean) {
  return useQuery({
    queryKey: collectionsKeys.cycles(),
    queryFn: enabled ? listCollectionCycles : skipToken,
  });
}

/**
 * Classes whose latest cycle has started and is close to its end with no
 * next cycle yet. The API folds "latest of its chain", "not frozen" and the
 * class's reminder count into `ending_soon`; nothing is stored or scheduled
 * for it. A cycle past its last date with no successor still counts.
 */
export function endingSoonCycles(cycles: readonly CollectionCycle[]): CollectionCycle[] {
  return cycles.filter((cycle) => cycle.ending_soon && !cycle.frozen);
}
