import { useQuery } from "@tanstack/react-query";

import { getSession, listClassSessions } from "../api/sessions-api";
import { sessionsKeys } from "./sessions-keys";

export function useSessionsList(classId: string | undefined, params: { from: string; to: string }) {
  return useQuery({
    queryKey: sessionsKeys.list(classId ?? "", params),
    queryFn: () => listClassSessions(classId!, params),
    enabled: Boolean(classId),
  });
}

export function useSession(sessionId: string | undefined) {
  return useQuery({
    queryKey: sessionsKeys.detail(sessionId ?? ""),
    queryFn: () => getSession(sessionId!),
    enabled: Boolean(sessionId),
  });
}
