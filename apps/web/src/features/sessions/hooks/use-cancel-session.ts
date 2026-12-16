import { useMutation, useQueryClient } from "@tanstack/react-query";

import { cancelSession, cancelSessionOnDate } from "../api/sessions-api";
import type { CancelSessionInput } from "../schemas/sessions-schemas";
import { sessionsKeys } from "./sessions-keys";

/**
 * What a cancel applies to: a session already on file, or a date of the class
 * calendar the API has not materialised yet (a projected future session).
 */
export type CancelSessionTarget =
  { kind: "session"; sessionId: string } | { kind: "date"; classId: string; date: string };

/**
 * Cache roots other features own, matched by value: `sessions` sits below
 * every consumer in the import graph and cannot import them. The dashboard
 * lists sessions waiting for attendance; tuition places each date in its
 * cycle and projects the cycle's end, both of which move on a cancel.
 */
const dashboardPendingSessionsKey = ["dashboard", "pending-sessions"] as const;
const tuitionCyclesKey = ["tuition", "cycles"] as const;

export function useCancelSession(target: CancelSessionTarget) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CancelSessionInput) =>
      target.kind === "session"
        ? cancelSession(target.sessionId, input)
        : cancelSessionOnDate(target.classId, target.date, input),
    onSuccess: (session) => {
      void queryClient.invalidateQueries({ queryKey: sessionsKeys.detail(session.id) });
      void queryClient.invalidateQueries({ queryKey: sessionsKeys.roster(session.id) });
      void queryClient.invalidateQueries({ queryKey: sessionsKeys.lists() });
      void queryClient.invalidateQueries({ queryKey: dashboardPendingSessionsKey });
      void queryClient.invalidateQueries({ queryKey: tuitionCyclesKey });
    },
  });
}
