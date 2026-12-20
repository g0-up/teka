import { http, HttpResponse } from "msw";

import { API_URL, fail, listMeta, ok } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";

import type {
  CandidateGroup,
  CenterTemplates,
  ClassTemplate,
  ClassZaloGroup,
  NoticePreview,
  NoticeRecord,
  TemplateProblem,
} from "../schemas/group-notice-schemas";

export const CLASS_ID = "30000000-0000-4000-8000-000000000001";
export const OTHER_CLASS_ID = "30000000-0000-4000-8000-000000000002";
export const PERIOD_ID = "40000000-0000-4000-8000-000000000001";

export const CATALOG = [
  { key: "ten_lop", label: "Tên lớp" },
  { key: "thang", label: "Tháng" },
  { key: "han_dong", label: "Hạn đóng" },
];

export function makeCandidate(overrides: Partial<CandidateGroup> = {}): CandidateGroup {
  return {
    group_id: "g-1",
    name: "Phụ huynh lớp Toán 5A",
    member_count: 24,
    role: "owner",
    community: false,
    e2ee: false,
    locked: false,
    may_mention_all: true,
    bound_class: null,
    disabled_reason: null,
    ...overrides,
  };
}

export function makePreview(overrides: Partial<NoticePreview> = {}): NoticePreview {
  return {
    text: "@All Thông báo học phí Tháng 12/2026 lớp Toán 5A",
    units: 48,
    max_units: 2000,
    mentions: [{ pos: 0, len: 4 }],
    dropped: [],
    problems: [],
    model: "per_session",
    period: { id: PERIOD_ID, kind: "month", label: "Tháng 12/2026", issued: true, closed: true },
    ...overrides,
  };
}

export function makeRecord(overrides: Partial<NoticeRecord> = {}): NoticeRecord {
  return {
    id: "r-1",
    period_id: PERIOD_ID,
    notice_key: "month:2026-12",
    channel: "zalo_group",
    status: "sent",
    error_code: null,
    group_name: "Phụ huynh lớp Toán 5A",
    rendered_text: "@All Thông báo học phí",
    sent_by: "t-1",
    sent_by_name: "Cô Lan",
    created_at: "2026-12-19T03:00:00Z",
    finished_at: "2026-12-19T03:00:02Z",
    ...overrides,
  };
}

/** The class's binding plus a fixed candidate list; counts what the card sent. */
export function mockClassGroup(initial: ClassZaloGroup, candidates: CandidateGroup[] = []) {
  const state = {
    group: initial,
    calls: { candidates: 0, put: 0, delete: 0 },
    putBodies: [] as unknown[],
  };
  const path = `${API_URL}/classes/:id/zalo-group`;
  server.use(
    http.get(path, () => HttpResponse.json(ok(state.group))),
    http.get(`${path}/candidates`, () => {
      state.calls.candidates += 1;
      return HttpResponse.json(ok({ groups: candidates }));
    }),
    http.put(path, async ({ request }) => {
      state.calls.put += 1;
      const body = (await request.json()) as { group_id: string };
      state.putBodies.push(body);
      const picked = candidates.find((group) => group.group_id === body.group_id);
      state.group = {
        group_id: body.group_id,
        group_name: picked?.name ?? body.group_id,
        picked_at: "2026-12-20T03:00:00Z",
        state: "ok",
      };
      return HttpResponse.json(ok(state.group));
    }),
    http.delete(path, () => {
      state.calls.delete += 1;
      state.group = { group_name: null, picked_at: null, state: "ok" };
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return state;
}

export function makeCenterTemplates(overrides: Partial<CenterTemplates> = {}): CenterTemplates {
  return {
    max_units: 2000,
    monthly_due_day: null,
    cycle: {
      model: "cycle",
      template: null,
      default: "@All Học phí {dot_so} lớp {ten_lop}",
      catalog: CATALOG,
    },
    per_session: {
      model: "per_session",
      template: null,
      default: "@All Học phí {thang} lớp {ten_lop}",
      catalog: CATALOG,
    },
    ...overrides,
  };
}

export function makeClassTemplate(overrides: Partial<ClassTemplate> = {}): ClassTemplate {
  return {
    class_id: CLASS_ID,
    model: "per_session",
    level: "center",
    body: "Lớp {ten_lop}",
    stored: null,
    max_units: 2000,
    catalog: CATALOG,
    ...overrides,
  };
}

interface TemplateMockOptions {
  /** Problems the preview reports for a body containing the key. */
  problemsFor?: Record<string, TemplateProblem[]>;
  classes?: { id: string; name: string; model: "cycle" | "per_session" }[];
  period?: NoticePreview["period"];
}

/** Where "@All" is a mention by the server's rule: no letter, digit or "_" after it. */
function mentionsIn(text: string): NoticePreview["mentions"] {
  return [...text.matchAll(/@All(?![\p{L}\p{Nd}_])/gu)].map((match) => ({
    pos: match.index,
    len: 4,
  }));
}

/**
 * Center and class templates, the preview and the due day. The preview echoes
 * the draft so a test can tell which body it rendered.
 */
export function mockTemplates(
  center: CenterTemplates = makeCenterTemplates(),
  classTemplate: ClassTemplate = makeClassTemplate(),
  options: TemplateMockOptions = {},
) {
  const state = {
    center,
    classTemplate,
    previews: [] as { classId: string; body?: string; period_id?: string }[],
    centerPuts: [] as { model: string; body: string }[],
    classPuts: [] as string[],
    dueDays: [] as (number | null)[],
  };
  server.use(
    http.get(`${API_URL}/centers/me/group-notice-templates`, () =>
      HttpResponse.json(ok(state.center)),
    ),
    http.put(`${API_URL}/centers/me/group-notice-templates/:model`, async ({ params, request }) => {
      const model = params.model as "cycle" | "per_session";
      const { body } = (await request.json()) as { body: string };
      state.centerPuts.push({ model, body });
      const saved = {
        ...state.center[model],
        template: { body, updated_at: "2026-12-20T03:00:00Z", updated_by: "t-1" },
      };
      state.center = { ...state.center, [model]: saved };
      return HttpResponse.json(ok(saved));
    }),
    http.get(`${API_URL}/classes/:id/group-notice-template`, () =>
      HttpResponse.json(ok(state.classTemplate)),
    ),
    http.put(`${API_URL}/classes/:id/group-notice-template`, async ({ request }) => {
      const { body } = (await request.json()) as { body: string };
      state.classPuts.push(body);
      if (body.includes("{sai}")) {
        return HttpResponse.json(
          fail("TEMPLATE_INVALID", "Mẫu tin có lỗi", undefined, {
            problems: [
              {
                line: 1,
                code: "unknown_variable",
                variable: "sai",
                message: "Không có biến {sai}",
              },
            ],
          }),
          { status: 422 },
        );
      }
      state.classTemplate = {
        ...state.classTemplate,
        level: "class",
        body,
        stored: { body, updated_at: "2026-12-20T03:00:00Z", updated_by: "t-1" },
      };
      return HttpResponse.json(ok(state.classTemplate));
    }),
    http.post(`${API_URL}/classes/:id/group-notice/preview`, async ({ params, request }) => {
      const input = (await request.json()) as { body?: string; period_id?: string };
      state.previews.push({ classId: params.id as string, ...input });
      const body = input.body ?? state.classTemplate.body;
      const problems = Object.entries(options.problemsFor ?? {})
        .filter(([key]) => body.includes(key))
        .flatMap(([, list]) => list);
      const text = problems.length > 0 ? "" : `Xem trước: ${body}`;
      return HttpResponse.json(
        ok(
          makePreview({
            text,
            units: body.length,
            mentions: mentionsIn(text),
            problems,
            period: options.period === undefined ? makePreview().period : options.period,
          }),
        ),
      );
    }),
    http.get(`${API_URL}/classes`, ({ request }) => {
      const page = Number(new URL(request.url).searchParams.get("page") ?? "1");
      const items = (options.classes ?? []).map((item) => ({
        id: item.id,
        name: item.name,
        tuition: { model: item.model },
      }));
      return HttpResponse.json(ok(page === 1 ? items : [], listMeta(items.length, page, 100)));
    }),
    http.put(`${API_URL}/centers/me/monthly-due-day`, async ({ request }) => {
      const { day } = (await request.json()) as { day: number | null };
      state.dueDays.push(day);
      state.center = { ...state.center, monthly_due_day: day };
      return HttpResponse.json(ok({ day }));
    }),
  );
  return state;
}

interface Refusal {
  status: number;
  code: string;
  message?: string;
  details?: Record<string, unknown>;
}

/** `network` drops the connection, as a timeout or an offline client sees it. */
type SendReply = { record: NoticeRecord } | { network: true } | Refusal;

type ManualReply = Refusal;

/**
 * The send routes. `replies` answers each POST in turn (the last repeats);
 * `bodies` keeps what the dialog posted. `manualReplies` does the same for the
 * manual record route, which records successfully once they run out.
 */
export function mockSend(
  replies: SendReply[],
  history: NoticeRecord[] = [],
  manualReplies: ManualReply[] = [],
) {
  const state = {
    bodies: [] as { period_id: string; resend: boolean }[],
    manual: [] as { period_id: string }[],
    history,
    historyReads: 0,
  };
  const path = `${API_URL}/classes/:id/group-notices`;
  server.use(
    http.get(path, () => {
      state.historyReads += 1;
      return HttpResponse.json(ok({ notice_key: "month:2026-12", records: state.history }));
    }),
    http.post(path, async ({ request }) => {
      const body = (await request.json()) as { period_id: string; resend: boolean };
      state.bodies.push(body);
      const reply = replies[Math.min(state.bodies.length - 1, replies.length - 1)]!;
      if ("network" in reply) {
        return HttpResponse.error();
      }
      if ("record" in reply) {
        state.history = [reply.record, ...state.history];
        return HttpResponse.json(ok(reply.record), { status: 201 });
      }
      return HttpResponse.json(
        fail(reply.code, reply.message ?? "Từ chối", undefined, reply.details),
        { status: reply.status },
      );
    }),
    http.post(`${path}/manual`, async ({ request }) => {
      const body = (await request.json()) as { period_id: string };
      state.manual.push(body);
      const refusal = manualReplies[state.manual.length - 1];
      if (refusal) {
        return HttpResponse.json(
          fail(refusal.code, refusal.message ?? "Từ chối", undefined, refusal.details),
          { status: refusal.status },
        );
      }
      const record = makeRecord({ id: "r-manual", channel: "zalo_manual", status: "sent" });
      state.history = [record, ...state.history];
      return HttpResponse.json(ok(record), { status: 201 });
    }),
  );
  return state;
}
