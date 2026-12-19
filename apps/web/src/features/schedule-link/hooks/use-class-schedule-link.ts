import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  getClassScheduleLink,
  issueClassScheduleLink,
  revokeClassScheduleLink,
} from "../api/schedule-link-api";
import type { ClassScheduleLink } from "../schemas/schedule-link-schemas";

/**
 * Whether the link opens depends on the class's status and end date, which
 * are edited elsewhere; `shareState` is part of the key so a change to either
 * reads the link again instead of showing a stale "active".
 */
export const scheduleLinkKeys = {
  forClass: (classId: string) => ["schedule-link", "class", classId] as const,
  detail: (classId: string, shareState: string) =>
    [...scheduleLinkKeys.forClass(classId), shareState] as const,
};

const NO_LINK: ClassScheduleLink = { url: null, created_at: null, expires_on: null, active: false };

export function useClassScheduleLink(classId: string, shareState: string) {
  return useQuery({
    queryKey: scheduleLinkKeys.detail(classId, shareState),
    queryFn: () => getClassScheduleLink(classId),
  });
}

export function useIssueClassScheduleLink(classId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => issueClassScheduleLink(classId),
    // A read still in flight would land after the change and put the old,
    // now dead URL back in the card.
    onMutate: () => queryClient.cancelQueries({ queryKey: scheduleLinkKeys.forClass(classId) }),
    onSuccess: (link) =>
      queryClient.setQueriesData({ queryKey: scheduleLinkKeys.forClass(classId) }, link),
  });
}

export function useRevokeClassScheduleLink(classId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => revokeClassScheduleLink(classId),
    // A read still in flight would land after the change and put the old,
    // now dead URL back in the card.
    onMutate: () => queryClient.cancelQueries({ queryKey: scheduleLinkKeys.forClass(classId) }),
    onSuccess: () =>
      queryClient.setQueriesData({ queryKey: scheduleLinkKeys.forClass(classId) }, NO_LINK),
  });
}
