import { apiClient } from "@/lib/api/client";
import { parseData, parseList } from "@/lib/api/envelope";

import {
  candidatesSchema,
  centerTemplatesSchema,
  classOptionSchema,
  classTemplateSchema,
  classZaloGroupSchema,
  modelTemplatesSchema,
  monthlyDueDaySchema,
  noticeHistorySchema,
  noticeRecordSchema,
  previewSchema,
  type CandidateGroup,
  type CenterTemplates,
  type ClassOption,
  type ClassTemplate,
  type ClassZaloGroup,
  type ModelTemplates,
  type NoticeHistory,
  type NoticePreview,
  type NoticeRecord,
  type TuitionModel,
} from "../schemas/group-notice-schemas";

const groupPath = (classId: string) => `/classes/${classId}/zalo-group`;
const classTemplatePath = (classId: string) => `/classes/${classId}/group-notice-template`;
const noticesPath = (classId: string) => `/classes/${classId}/group-notices`;

/**
 * Longer than the server's own budgets: a group send may take about 28s
 * (session warm-up, pre-flight and the send itself) and the group list up to
 * 25s. Giving up earlier reports a failure for a send the server still
 * finishes, which invites a duplicate pasted by hand.
 */
export const ZALO_GROUP_TIMEOUT_MS = 35_000;

// --- Binding ---

/** Everyone who can read the class; `group_id` and `state` reach the owner only. */
export async function getClassZaloGroup(classId: string): Promise<ClassZaloGroup> {
  const res = await apiClient.get<unknown>(groupPath(classId));
  return parseData(classZaloGroupSchema, res.data);
}

/** Owner only. A live, rate-limited call to Zalo; the list is never stored. */
export async function getGroupCandidates(classId: string): Promise<CandidateGroup[]> {
  const res = await apiClient.get<unknown>(`${groupPath(classId)}/candidates`, {
    timeout: ZALO_GROUP_TIMEOUT_MS,
  });
  return parseData(candidatesSchema, res.data).groups;
}

/** Owner only. The server reads the group's name and role from Zalo itself. */
export async function bindClassZaloGroup(
  classId: string,
  groupId: string,
): Promise<ClassZaloGroup> {
  const res = await apiClient.put<unknown>(groupPath(classId), { group_id: groupId });
  return parseData(classZaloGroupSchema, res.data);
}

/** Owner only. Succeeds when the class has no group. */
export async function unbindClassZaloGroup(classId: string): Promise<void> {
  await apiClient.delete(groupPath(classId));
}

// --- Templates, preview and due day ---

export async function getCenterTemplates(): Promise<CenterTemplates> {
  const res = await apiClient.get<unknown>("/centers/me/group-notice-templates");
  return parseData(centerTemplatesSchema, res.data);
}

/** 422 TEMPLATE_INVALID carries every problem in `details.problems`. */
export async function saveCenterTemplate(
  model: TuitionModel,
  body: string,
): Promise<ModelTemplates> {
  const res = await apiClient.put<unknown>(`/centers/me/group-notice-templates/${model}`, { body });
  return parseData(modelTemplatesSchema, res.data);
}

/** Back to the system default. */
export async function resetCenterTemplate(model: TuitionModel): Promise<ModelTemplates> {
  const res = await apiClient.delete<unknown>(`/centers/me/group-notice-templates/${model}`);
  return parseData(modelTemplatesSchema, res.data);
}

export async function getClassTemplate(classId: string): Promise<ClassTemplate> {
  const res = await apiClient.get<unknown>(classTemplatePath(classId));
  return parseData(classTemplateSchema, res.data);
}

export async function saveClassTemplate(classId: string, body: string): Promise<ClassTemplate> {
  const res = await apiClient.put<unknown>(classTemplatePath(classId), { body });
  return parseData(classTemplateSchema, res.data);
}

/** Drops the class's own template so the center's (or the default) applies. */
export async function resetClassTemplate(classId: string): Promise<ClassTemplate> {
  const res = await apiClient.delete<unknown>(classTemplatePath(classId));
  return parseData(classTemplateSchema, res.data);
}

export interface PreviewInput {
  /** A draft; absent renders the template that applies to the class. */
  body?: string;
  /** Absent renders the class's latest cycle or month. */
  periodId?: string;
}

/** Writes nothing. Template problems come back in `problems`, not as a 422. */
export async function previewNotice(classId: string, input: PreviewInput): Promise<NoticePreview> {
  const payload: { body?: string; period_id?: string } = {};
  if (input.body !== undefined) payload.body = input.body;
  if (input.periodId !== undefined) payload.period_id = input.periodId;
  const res = await apiClient.post<unknown>(`/classes/${classId}/group-notice/preview`, payload);
  return parseData(previewSchema, res.data);
}

/** `day` 1..28 of the month after the billed month; null clears it. */
export async function setMonthlyDueDay(day: number | null): Promise<number | null> {
  const res = await apiClient.put<unknown>("/centers/me/monthly-due-day", { day });
  return parseData(monthlyDueDaySchema, res.data).day;
}

/** The API's page cap; a center with more active classes is read page by page. */
const CLASS_PAGE_SIZE = 100;
const MAX_CLASS_PAGES = 20;

/**
 * Active classes billed under `model`, for the center editor's preview
 * selector. `GET /classes` has no model filter, so every active page is read
 * and filtered here.
 */
export async function listActiveClassesOfModel(model: TuitionModel): Promise<ClassOption[]> {
  const out: ClassOption[] = [];
  for (let page = 1; page <= MAX_CLASS_PAGES; page += 1) {
    const res = await apiClient.get<unknown>("/classes", {
      params: { status: "active", page, per_page: CLASS_PAGE_SIZE, sort: "name" },
    });
    const { items, meta } = parseList(classOptionSchema, res.data);
    out.push(...items.filter((item) => (item.tuition?.model ?? "per_session") === model));
    if (page >= meta.total_pages) break;
  }
  return out;
}

// --- Sending ---

/** 201 with the record; every refusal is an `ApiError` keyed on its code. */
export async function sendGroupNotice(
  classId: string,
  periodId: string,
  resend: boolean,
): Promise<NoticeRecord> {
  const res = await apiClient.post<unknown>(
    noticesPath(classId),
    { period_id: periodId, resend },
    { timeout: ZALO_GROUP_TIMEOUT_MS },
  );
  return parseData(noticeRecordSchema, res.data);
}

/** Records that the owner pasted the notice into the group by hand. */
export async function recordManualNotice(classId: string, periodId: string): Promise<NoticeRecord> {
  const res = await apiClient.post<unknown>(`${noticesPath(classId)}/manual`, {
    period_id: periodId,
  });
  return parseData(noticeRecordSchema, res.data);
}

export async function getNoticeHistory(classId: string, periodId: string): Promise<NoticeHistory> {
  const res = await apiClient.get<unknown>(noticesPath(classId), {
    params: { period_id: periodId },
  });
  return parseData(noticeHistorySchema, res.data);
}
