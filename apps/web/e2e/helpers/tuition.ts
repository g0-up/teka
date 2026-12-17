import { expect, type APIRequestContext } from "@playwright/test";

import { apiLoginAsOwner } from "./auth.js";

const WEEKDAY_SHORT = ["CN", "T2", "T3", "T4", "T5", "T6", "T7"] as const;

function toIso(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${date.getFullYear()}-${month}-${day}`;
}

/** `iso` moved by `days`, on the calendar (no time zone drift). */
export function addDaysIso(iso: string, days: number): string {
  const [year, month, day] = iso.split("-").map(Number);
  return toIso(new Date(year, month - 1, day + days));
}

/**
 * The first Monday at least `minDays` from today. A cycle class that starts
 * there sits in a month nobody has closed yet, whatever day the run happens on.
 */
export function mondayAtLeastDaysAhead(minDays: number): string {
  const date = new Date();
  date.setDate(date.getDate() + minDays);
  while (date.getDay() !== 1) date.setDate(date.getDate() + 1);
  return toIso(date);
}

/** The web's short date for a cycle date, e.g. `"T2 21/09"`. */
export function weekdayDateLabel(iso: string): string {
  const [year, month, day] = iso.split("-").map(Number);
  const date = new Date(year, month - 1, day);
  return `${WEEKDAY_SHORT[date.getDay()]} ${String(day).padStart(2, "0")}/${String(month).padStart(2, "0")}`;
}

export interface OwnerApi {
  request: APIRequestContext;
  headers: Record<string, string>;
}

export async function ownerApi(request: APIRequestContext): Promise<OwnerApi> {
  const token = await apiLoginAsOwner(request);
  return { request, headers: { Authorization: `Bearer ${token}` } };
}

export async function postJson<T>(api: OwnerApi, path: string, data: unknown): Promise<T> {
  const response = await api.request.post(path, { headers: api.headers, data });
  expect(response.ok(), `${path} failed: ${response.status()} ${await response.text()}`).toBe(true);
  return ((await response.json()) as { data: T }).data;
}

async function getList<T>(api: OwnerApi, path: string): Promise<T[]> {
  const response = await api.request.get(path, { headers: api.headers });
  if (response.status() === 404) return [];
  expect(response.ok(), `${path} failed: ${response.status()}`).toBe(true);
  return ((await response.json()) as { data: T[] }).data;
}

/**
 * A class's cycles. The endpoint wraps them with the class's tuition setting
 * (`{ data: { cycles: [...] } }`); a class that is gone answers 404.
 */
async function getClassCycles(
  api: OwnerApi,
  classId: string,
): Promise<{ id: string; no: number }[]> {
  const path = `/api/v1/classes/${classId}/cycles`;
  const response = await api.request.get(path, { headers: api.headers });
  if (response.status() === 404) return [];
  expect(response.ok(), `${path} failed: ${response.status()}`).toBe(true);
  return ((await response.json()) as { data: { cycles: { id: string; no: number }[] } }).data
    .cycles;
}

/** Rows a tuition spec created, so cleanup removes exactly those and nothing else. */
export interface CreatedRows {
  classIds: string[];
  studentIds: string[];
  contactIds: string[];
}

export function emptyCreatedRows(): CreatedRows {
  return { classIds: [], studentIds: [], contactIds: [] };
}

/**
 * Removes the run's rows in dependency order: each class's cycles newest
 * first (their draft invoices go with them), the class's enrollments, then
 * students, contacts and the classes themselves. Every step reports its own
 * failure and lets the rest run, so one stuck row does not leak the others.
 */
export async function removeCreatedRows(api: OwnerApi, created: CreatedRows): Promise<string[]> {
  const failures: string[] = [];
  async function remove(label: string, path: string) {
    const response = await api.request.delete(path, { headers: api.headers });
    if (![200, 204, 404].includes(response.status())) {
      failures.push(`${label}: ${response.status()} ${await response.text()}`);
    }
  }

  for (const classId of created.classIds) {
    const cycles = await getClassCycles(api, classId);
    for (const cycle of [...cycles].sort((a, b) => b.no - a.no)) {
      await remove(`cycle ${cycle.no} of ${classId}`, `/api/v1/billing-cycles/${cycle.id}`);
    }
    const enrollments = await getList<{ id: string }>(
      api,
      `/api/v1/enrollments?class_id=${classId}&per_page=100`,
    );
    for (const enrollment of enrollments) {
      await remove(`enrollment ${enrollment.id}`, `/api/v1/enrollments/${enrollment.id}`);
    }
  }
  for (const id of created.studentIds) await remove(`student ${id}`, `/api/v1/students/${id}`);
  for (const id of created.contactIds) await remove(`contact ${id}`, `/api/v1/contacts/${id}`);
  for (const id of created.classIds) await remove(`class ${id}`, `/api/v1/classes/${id}`);

  created.classIds = [];
  created.studentIds = [];
  created.contactIds = [];
  return failures;
}
