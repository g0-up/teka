import { useQuery } from "@tanstack/react-query";

import { viewPublicSchedule } from "../api/schedule-link-api";

/**
 * A family keeps this page open in a chat app's browser for days: it reads
 * again when the tab regains focus, at most once a minute. A dead link fails
 * on the first answer instead of being retried.
 */
export function usePublicSchedule(token: string | undefined) {
  return useQuery({
    queryKey: ["schedule-link", "public", token ?? ""],
    queryFn: () => viewPublicSchedule(token!),
    enabled: Boolean(token),
    staleTime: 60_000,
    refetchOnWindowFocus: true,
    retry: false,
  });
}
