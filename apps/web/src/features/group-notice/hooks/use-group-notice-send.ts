import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { getNoticeHistory, recordManualNotice, sendGroupNotice } from "../api/group-notice-api";

import { groupNoticeKeys } from "./group-notice-keys";

export function useNoticeHistory(classId: string, periodId: string, enabled: boolean) {
  return useQuery({
    queryKey: groupNoticeKeys.history(classId, periodId),
    queryFn: () => getNoticeHistory(classId, periodId),
    enabled,
  });
}

/**
 * Every outcome, refusals included, can leave a record behind (a failed or
 * unknown attempt), so the history is read again after each one. Never
 * retried: a second post would be a second message in the group.
 */
export function useSendGroupNotice(classId: string, periodId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (resend: boolean) => sendGroupNotice(classId, periodId, resend),
    retry: false,
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: groupNoticeKeys.history(classId, periodId) }),
  });
}

export function useRecordManualNotice(classId: string, periodId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => recordManualNotice(classId, periodId),
    // A refusal can mean a send of the same notice is still running, whose
    // outcome then lands in the history; refresh it either way.
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: groupNoticeKeys.history(classId, periodId) }),
  });
}
