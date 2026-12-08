import type { ListClassSessionsParams } from "../api/sessions-api";

/**
 * Query-key factory for session reads and the attendance sheet built on them.
 * The values keep the `["attendance", "sessions", ...]` root they had when
 * this lived in the attendance feature, so cached entries and every
 * prefix-based invalidation elsewhere still match.
 */
export const sessionsKeys = {
  all: ["attendance", "sessions"] as const,
  lists: () => [...sessionsKeys.all, "list"] as const,
  list: (classId: string, params: ListClassSessionsParams) =>
    [...sessionsKeys.lists(), classId, params] as const,
  details: () => [...sessionsKeys.all, "detail"] as const,
  detail: (id: string) => [...sessionsKeys.details(), id] as const,
  rosters: () => [...sessionsKeys.all, "roster"] as const,
  roster: (id: string) => [...sessionsKeys.rosters(), id] as const,
  periods: () => [...sessionsKeys.all, "period-for-date"] as const,
  periodForDate: (sessionDate: string) => [...sessionsKeys.periods(), sessionDate] as const,
};
