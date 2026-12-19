import { http, HttpResponse } from "msw";

import { API_URL, fail, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";

import type { ClassScheduleLink, PublicSchedule } from "../schemas/schedule-link-schemas";

export const CLASS_ID = "20000000-0000-4000-8000-000000000001";
export const NO_LINK: ClassScheduleLink = {
  url: null,
  created_at: null,
  expires_on: null,
  active: false,
};

export function makeLink(overrides: Partial<ClassScheduleLink> = {}): ClassScheduleLink {
  return {
    url: "https://app.teka.dev/lich/first-token",
    created_at: "2026-12-19T03:00:00Z",
    expires_on: null,
    active: true,
    ...overrides,
  };
}

/**
 * A small fake of the three owner routes holding one link. `issued` lists the
 * links POST will hand out in turn; `calls` counts what the card sent.
 */
export function mockClassScheduleLink(
  initial: ClassScheduleLink,
  issued: ClassScheduleLink[] = [],
) {
  const state = { link: initial, calls: { get: 0, post: 0, delete: 0 } };
  const path = `${API_URL}/classes/:id/schedule-link`;
  server.use(
    http.get(path, () => {
      state.calls.get += 1;
      return HttpResponse.json(ok(state.link));
    }),
    http.post(path, () => {
      const next = issued[state.calls.post];
      state.calls.post += 1;
      if (!next) {
        return HttpResponse.json(
          fail("CONFLICT", "Lớp đã lưu trữ nên không thể chia sẻ lịch học"),
          { status: 409 },
        );
      }
      state.link = next;
      return HttpResponse.json(ok(next));
    }),
    http.delete(path, () => {
      state.calls.delete += 1;
      state.link = NO_LINK;
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return state;
}

export function makePublicSchedule(overrides: Partial<PublicSchedule> = {}): PublicSchedule {
  return {
    center_name: "Trung Tâm Bình Minh",
    class_name: "Toán 9A",
    room: "P.201",
    month: "2026-12",
    min_month: "2026-09",
    max_month: "2027-06",
    today: "2026-12-19",
    from: "2026-11-30",
    to: "2027-01-03",
    timetable: [{ weekday: 3, start_time: "18:00", duration_min: 90 }],
    sessions: [
      { date: "2026-12-16", start_time: "18:00", duration_min: 90, status: "held", makeup: false },
      {
        date: "2026-12-19",
        start_time: "09:15",
        duration_min: null,
        status: "planned",
        makeup: true,
      },
      {
        date: "2026-12-23",
        start_time: "18:00",
        duration_min: 90,
        status: "cancelled",
        makeup: false,
      },
    ],
    ...overrides,
  };
}

/** A month's answer, or a function of the month the page asked for. */
export type PublicSchedulePayload =
  PublicSchedule | ((month: string | undefined) => PublicSchedule);

/**
 * Answers `POST /schedule-links/view` for exactly one token; any other token
 * gets the API's single neutral 404. Later payloads are served on later
 * calls, repeating the last, so a test can script a reload. `months` records
 * the month each call asked for (undefined: the server's default).
 */
export function mockPublicSchedule(token: string, ...payloads: PublicSchedulePayload[]) {
  const record = { calls: 0, sawAuthorization: false, months: [] as (string | undefined)[] };
  server.use(
    http.post(`${API_URL}/schedule-links/view`, async ({ request }) => {
      const body = (await request.json()) as { token?: string; month?: string };
      record.sawAuthorization ||= request.headers.has("authorization");
      if (body.token !== token || payloads.length === 0) {
        return HttpResponse.json(fail("NOT_FOUND", "schedule link not found"), { status: 404 });
      }
      record.months.push(body.month);
      const payload = payloads[Math.min(record.calls, payloads.length - 1)]!;
      record.calls += 1;
      return HttpResponse.json(ok(typeof payload === "function" ? payload(body.month) : payload));
    }),
  );
  return record;
}
