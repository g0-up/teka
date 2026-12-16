import { http, HttpResponse } from "msw";

import { addDaysIso } from "@/lib/utils";
import { API_URL, fail, ok } from "@/test/msw/handlers";

import type {
  ClassTuition,
  DraftTuitionPreviewInput,
  TuitionPreview,
  UpdateClassTuitionInput,
} from "../schemas/tuition-schemas";

/** The class the standalone card tests render: Mon/Wed/Fri, preview counted from 21/09/2026. */
export const tuitionClassId = "c7000000-0000-4000-8000-000000000001";
export const tuitionClassWeekdays = [1, 3, 5] as const;
export const tuitionPreviewFrom = "2026-09-21";

/**
 * Dates the stored class still has from `tuitionPreviewFrom`: a finite
 * calendar, so a long enough cycle comes back `schedule_too_short`.
 */
export const tuitionClassAvailableSessions = 24;

interface PreviewArgs {
  from: string;
  weekdays: readonly number[];
  available: number;
  sessionCount: number;
  price: number;
  dueDays?: number;
  remindAt?: number;
}

function weekdayOf(iso: string): number {
  return new Date(`${iso}T00:00:00Z`).getUTCDay();
}

/**
 * Mirrors the API's preview: walk the weekly timetable from `from`, take the
 * first N dates, due `dueDays` after the first, prompt on the date that
 * leaves `remindAt` sessions.
 */
export function buildTuitionPreview(args: PreviewArgs): TuitionPreview {
  const dates: string[] = [];
  let day = args.from;
  while (dates.length < Math.min(args.sessionCount, args.available)) {
    if (args.weekdays.includes(weekdayOf(day))) dates.push(day);
    day = addDaysIso(day, 1);
  }
  const base = {
    from: args.from,
    session_count: args.sessionCount,
    available_sessions: args.available,
    default_unit_price: args.price,
    tuition_per_cycle: args.sessionCount * args.price,
  };
  const firstDay = dates[0] ?? null;
  const projectedEnd = dates[args.sessionCount - 1];
  if (args.available < args.sessionCount || firstDay === null || projectedEnd === undefined) {
    return {
      ...base,
      status: "schedule_too_short",
      first_day: firstDay,
      projected_end: null,
      due_date: null,
      prompt_date: null,
    };
  }
  return {
    ...base,
    status: "ok",
    first_day: firstDay,
    projected_end: projectedEnd,
    due_date: args.dueDays === undefined ? null : addDaysIso(firstDay, args.dueDays),
    prompt_date:
      args.remindAt === undefined ? null : (dates[args.sessionCount - args.remindAt - 1] ?? null),
  };
}

function optionalInt(value: string | null): number | undefined {
  return value === null ? undefined : Number(value);
}

function invalidPreview(sessionCount: number, price: number): Response | null {
  const fields: Record<string, string> = {};
  if (!Number.isInteger(sessionCount) || sessionCount < 1 || sessionCount > 60) {
    fields.session_count = "must be between 1 and 60";
  }
  if (!Number.isInteger(price) || price <= 0) {
    fields.default_unit_price = "must be greater than 0";
  }
  if (Object.keys(fields).length === 0) return null;
  return HttpResponse.json(fail("VALIDATION_ERROR", "invalid preview", fields), { status: 422 });
}

/** Requests the handlers received, for assertions on what the UI sent. */
export interface TuitionRequestLog {
  updates: { classId: string; body: UpdateClassTuitionInput }[];
  draftPreviews: DraftTuitionPreviewInput[];
}

const log: TuitionRequestLog = { updates: [], draftPreviews: [] };

export function getTuitionRequestLog(): TuitionRequestLog {
  return log;
}

export function resetTuitionRequestLog() {
  log.updates = [];
  log.draftPreviews = [];
}

/**
 * Both previews. The stored-class preview counts on `tuitionClassWeekdays`
 * whatever the class id, since the card tests have no class store.
 */
export const tuitionPreviewHandlers = [
  http.post(`${API_URL}/classes/tuition-preview`, async ({ request }) => {
    const body = (await request.json()) as DraftTuitionPreviewInput;
    log.draftPreviews.push(body);
    const invalid = invalidPreview(body.session_count, body.default_unit_price);
    if (invalid) return invalid;
    const from = body.start_date;
    const weekdays = body.schedules.map((row) => row.weekday);
    return HttpResponse.json(
      ok(
        buildTuitionPreview({
          from,
          weekdays,
          // An open-ended timetable always holds the next N dates.
          available: body.end_date ? countDates(from, body.end_date, weekdays) : body.session_count,
          sessionCount: body.session_count,
          price: body.default_unit_price,
          dueDays: body.due_days,
          remindAt: body.remind_at,
        }),
      ),
    );
  }),
  http.get(`${API_URL}/classes/:id/tuition-preview`, ({ request }) => {
    const query = new URL(request.url).searchParams;
    const sessionCount = Number(query.get("session_count"));
    const price = Number(query.get("default_unit_price"));
    const invalid = invalidPreview(sessionCount, price);
    if (invalid) return invalid;
    return HttpResponse.json(
      ok(
        buildTuitionPreview({
          from: tuitionPreviewFrom,
          weekdays: tuitionClassWeekdays,
          available: tuitionClassAvailableSessions,
          sessionCount,
          price,
          dueDays: optionalInt(query.get("due_days")),
          remindAt: optionalInt(query.get("remind_at")),
        }),
      ),
    );
  }),
];

function countDates(from: string, to: string, weekdays: readonly number[]): number {
  let count = 0;
  for (let day = from; day <= to; day = addDaysIso(day, 1)) {
    if (weekdays.includes(weekdayOf(day))) count += 1;
  }
  return count;
}

/** The tuition save answers with the class; this is the part the card reads. */
export const tuitionHandlers = [
  ...tuitionPreviewHandlers,
  http.put(`${API_URL}/classes/:id/tuition`, async ({ params, request }) => {
    const body = (await request.json()) as UpdateClassTuitionInput;
    const classId = String(params.id);
    log.updates.push({ classId, body });
    const tuition: ClassTuition =
      body.model === "cycle"
        ? {
            model: "cycle",
            session_count: body.session_count ?? null,
            due_days: body.due_days ?? null,
            remind_at: body.remind_at ?? null,
          }
        : { model: "per_session", session_count: null, due_days: null, remind_at: null };
    return HttpResponse.json(
      ok({ id: classId, name: "Toán 6A", default_unit_price: body.default_unit_price, tuition }),
    );
  }),
];
