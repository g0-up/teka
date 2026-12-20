import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  bindClassZaloGroup,
  getClassZaloGroup,
  getGroupCandidates,
  unbindClassZaloGroup,
} from "../api/group-notice-api";
import type { ClassZaloGroup } from "../schemas/group-notice-schemas";

import { groupNoticeKeys } from "./group-notice-keys";

export function useClassZaloGroup(classId: string) {
  return useQuery({
    queryKey: groupNoticeKeys.group(classId),
    queryFn: () => getClassZaloGroup(classId),
  });
}

/**
 * Every read is a live, rate-limited call from the owner's Zalo account, so
 * the list loads only while the picker is open, is dropped as soon as it
 * closes, and never refetches on its own.
 */
export function useGroupCandidates(classId: string, open: boolean) {
  return useQuery({
    queryKey: groupNoticeKeys.candidates(classId),
    queryFn: () => getGroupCandidates(classId),
    enabled: open,
    gcTime: 0,
    staleTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
}

/**
 * A rebind also moves the group off the "Đang gắn với lớp X" state of every
 * other class's picker, which is read fresh on each open, so only this class's
 * binding needs replacing.
 */
export function useBindClassZaloGroup(classId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (groupId: string) => bindClassZaloGroup(classId, groupId),
    onMutate: () => queryClient.cancelQueries({ queryKey: groupNoticeKeys.group(classId) }),
    onSuccess: (group) => queryClient.setQueryData(groupNoticeKeys.group(classId), group),
  });
}

/**
 * With no group there is nothing for the linked account to differ from, so
 * only "not_linked" survives the unbind.
 */
function withoutGroup(previous: ClassZaloGroup | undefined): ClassZaloGroup {
  return {
    group_name: null,
    picked_at: null,
    state: previous?.state === "not_linked" ? "not_linked" : "ok",
  };
}

export function useUnbindClassZaloGroup(classId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => unbindClassZaloGroup(classId),
    onMutate: () => queryClient.cancelQueries({ queryKey: groupNoticeKeys.group(classId) }),
    onSuccess: () =>
      queryClient.setQueryData<ClassZaloGroup>(groupNoticeKeys.group(classId), withoutGroup),
  });
}
