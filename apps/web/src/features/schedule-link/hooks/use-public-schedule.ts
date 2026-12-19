import { keepPreviousData, useQuery } from "@tanstack/react-query";

import { viewPublicSchedule } from "../api/schedule-link-api";

/**
 * A family keeps this page open in a chat app's browser for days: it reads
 * again when the tab regains focus, at most once a minute. A dead link fails
 * on the first answer instead of being retried. Each month is its own cache
 * entry; while the next one loads, the previous answer stays as placeholder
 * so the page keeps its header and timetable.
 */
export function usePublicSchedule(token: string | undefined, month?: string) {
  return useQuery({
    queryKey: ["schedule-link", "public", token ?? "", month ?? "default"],
    queryFn: () => viewPublicSchedule(token!, month),
    enabled: Boolean(token),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
    refetchOnWindowFocus: true,
    retry: false,
  });
}
