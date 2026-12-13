import { useQuery } from "@tanstack/react-query";

import { useCenterContext } from "@/features/center";

import { getReviewQueue } from "../api/teaching-api";
import type { QueueItemResponse } from "../schemas/teaching-schemas";
import { teachingKeys } from "./teaching-keys";

/**
 * Center-wide pending-plan count, read by the sidebar nav dot and the
 * lesson-plans header (the page builds its table from per-class queries, one
 * page of classes at a time, so it cannot count across every class). Gated on the resolved `teaching.review_queue` permission so an
 * account without it never even issues the request (the server would 403 it);
 * plan actions invalidate this key, so approving/redoing drains the count.
 * Same name and semantics as the retired store hook: number-stable (`select`
 * keeps re-renders to actual count changes), 0 while the permission or the
 * queue is still resolving.
 */
export function usePendingPlanCount(): number {
  const { has } = useCenterContext();
  const query = useQuery({
    queryKey: teachingKeys.reviewQueue(),
    queryFn: getReviewQueue,
    enabled: has("teaching.review_queue"),
    select: (rows: QueueItemResponse[]) => rows.length,
  });
  return query.data ?? 0;
}
