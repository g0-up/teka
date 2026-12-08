import { apiClient } from "@/lib/api/client";
import { parseData } from "@/lib/api/envelope";

import { sessionSchema, type Session } from "../schemas/sessions-schemas";

/**
 * There is no top-level `GET /sessions?...` list — sessions are always listed
 * per class (`sessions.listRange`, `apps/api/internal/features/sessions/
 * handler.go`), which conveniently matches the Design Spec's class-pill-tabs
 * filter. Generates any missing rows for `[from, to]` from the class's
 * schedules before returning, capped at a 400-day range server-side.
 */
/**
 * `readonly: true` returns only the sessions already on file and skips the
 * 400-day window cap; without it the API materialises the timetable first.
 */
export interface ListClassSessionsParams {
  from: string;
  to: string;
  readonly?: boolean;
}

export async function listClassSessions(
  classId: string,
  params: ListClassSessionsParams,
): Promise<Session[]> {
  const res = await apiClient.get<unknown>(`/classes/${classId}/sessions`, { params });
  return parseData(sessionSchema.array(), res.data);
}

/** `GET /sessions/:id` — one session's header fields (class name, date, status). */
export async function getSession(sessionId: string): Promise<Session> {
  const res = await apiClient.get<unknown>(`/sessions/${sessionId}`);
  return parseData(sessionSchema, res.data);
}
