import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { getCenterMe, removeMember, renameCenter, setTransferInfo } from "../api/center-api";
import type { CenterMe } from "../schemas/center-schemas";

export const centerKeys = {
  me: ["center", "me"] as const,
};

export function useCenter() {
  return useQuery({ queryKey: centerKeys.me, queryFn: getCenterMe });
}

export function useRenameCenter() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: renameCenter,
    onSuccess: (me) => queryClient.setQueryData(centerKeys.me, me),
  });
}

export function useRemoveMember() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: removeMember,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: centerKeys.me }),
  });
}

/**
 * Saves the transfer line and patches it into the owner's cached read model,
 * so the page shows the saved value and its update time without a refetch.
 */
export function useSetTransferInfo() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: setTransferInfo,
    onSuccess: (saved) =>
      queryClient.setQueryData<CenterMe>(centerKeys.me, (current) =>
        current && "members" in current
          ? { ...current, center: { ...current.center, ...saved } }
          : current,
      ),
  });
}
