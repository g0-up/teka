import { apiClient } from "@/lib/api/client";
import { parseData } from "@/lib/api/envelope";

import {
  classScheduleLinkSchema,
  publicScheduleSchema,
  type ClassScheduleLink,
  type PublicSchedule,
} from "../schemas/schedule-link-schemas";

const linkPath = (classId: string) => `/classes/${classId}/schedule-link`;

export async function getClassScheduleLink(classId: string): Promise<ClassScheduleLink> {
  const res = await apiClient.get<unknown>(linkPath(classId));
  return parseData(classScheduleLinkSchema, res.data);
}

/** Creates the link, or replaces it: the previous URL stops working at once. */
export async function issueClassScheduleLink(classId: string): Promise<ClassScheduleLink> {
  const res = await apiClient.post<unknown>(linkPath(classId));
  return parseData(classScheduleLinkSchema, res.data);
}

/** Idempotent server-side: revoking a class with no link is still a 204. */
export async function revokeClassScheduleLink(classId: string): Promise<void> {
  await apiClient.delete(linkPath(classId));
}

/**
 * The token travels in the body, not the URL, so it stays out of access logs.
 * Every dead link (unknown, replaced, revoked, expired, archived class)
 * answers the same 404; the caller renders one neutral message. Without
 * `month` (YYYY-MM) the server answers the current month; a month outside
 * the class's bounds comes back as the nearest bound.
 */
export async function viewPublicSchedule(token: string, month?: string): Promise<PublicSchedule> {
  const res = await apiClient.post<unknown>(
    "/schedule-links/view",
    month ? { token, month } : { token },
  );
  return parseData(publicScheduleSchema, res.data);
}
