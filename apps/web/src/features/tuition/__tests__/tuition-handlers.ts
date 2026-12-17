import { http, HttpResponse } from "msw";

import { addDaysIso, localTodayIso } from "@/lib/utils";
import { API_URL, fail, ok } from "@/test/msw/handlers";

import type {
  ClassCycles,
  CycleCandidate,
  CycleDetail,
  CycleDraft,
  CycleInvoice,
  CycleInvoiceStats,
  CycleSession,
  CycleSummary,
  OpenCycleInput,
  SwitchPreview,
} from "../schemas/cycle-schemas";
import {
  refundPayout,
  type CreateRefundInput,
  type Refund,
  type RefundPreview,
  type RefundReason,
} from "../schemas/refund-schemas";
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

// --- Cycles: one in-memory class the cycle tests seed before each test ---

export const cycleClassId = tuitionClassId;
export const cycleClassName = "Toán 6A";

export function emptyCycleStats(): CycleInvoiceStats {
  return {
    count: 0,
    draft: 0,
    issued: 0,
    partially_paid: 0,
    paid: 0,
    void: 0,
    total_due: 0,
    total_paid: 0,
    total_remaining: 0,
    draft_total: 0,
  };
}

/** A cycle of eight sessions at 150.000 ₫ from Monday 21/09/2026, not started. */
export function buildCycleSummary(overrides: Partial<CycleSummary> = {}): CycleSummary {
  const no = overrides.no ?? 1;
  return {
    id: `cycle-${no}`,
    class_id: cycleClassId,
    no,
    session_count: 8,
    unit_price: 150000,
    anchor_start: "2026-09-21",
    first: "2026-09-21",
    last: "2026-10-07",
    passed: 0,
    remaining: 8,
    due_on: "2026-09-28",
    running: false,
    ending_soon: false,
    can_delete: true,
    frozen: false,
    coverage_until: null,
    invoices: emptyCycleStats(),
    ...overrides,
  };
}

export function buildCycleInvoice(overrides: Partial<CycleInvoice> = {}): CycleInvoice {
  const quantity = overrides.quantity ?? 8;
  const unitPrice = overrides.unit_price ?? 150000;
  return {
    id: "invoice-1",
    cycle_id: "cycle-1",
    enrollment_id: "enrollment-1",
    student_id: "student-1",
    contact_id: "contact-1",
    student_name: "Nguyễn An",
    contact_name: "Chị Hoa",
    status: "draft",
    quantity,
    unit_price: unitPrice,
    current_charge: quantity * unitPrice,
    adjustment_total: 0,
    total_due: quantity * unitPrice,
    paid_amount: 0,
    due_on: "2026-09-28",
    created_at: "2026-09-14T08:00:00Z",
    ...overrides,
  };
}

export function buildCycleCandidate(overrides: Partial<CycleCandidate> = {}): CycleCandidate {
  return {
    enrollment_id: "enrollment-1",
    student_id: "student-1",
    student_name: "Nguyễn An",
    started_on: "2026-09-01",
    ended_on: null,
    quantity: 8,
    amount: 1200000,
    due_on: "2026-09-28",
    in_previous_cycle: false,
    ...overrides,
  };
}

/**
 * Mon/Wed/Fri dates from `from`, each placed in a cycle of `perCycle`
 * sessions numbered from `firstCycleNo`; `null` places them outside every
 * cycle (the class has none yet).
 */
export function buildCycleSessions(
  from: string,
  count: number,
  placement: { firstCycleNo: number; perCycle: number } | null,
): CycleSession[] {
  const out: CycleSession[] = [];
  for (let day = from; out.length < count; day = addDaysIso(day, 1)) {
    if (!tuitionClassWeekdays.includes(weekdayOf(day) as 1 | 3 | 5)) continue;
    const index = out.length;
    out.push({
      date: day,
      cycle_no: placement ? placement.firstCycleNo + Math.floor(index / placement.perCycle) : null,
      position: placement ? (index % placement.perCycle) + 1 : null,
      session_count: placement ? placement.perCycle : null,
      status: "planned",
      off_schedule: false,
      cancel_reason: null,
      session_id: null,
    });
  }
  return out;
}

interface CycleStore {
  tuition: ClassCycles["tuition"];
  step: ClassCycles["step"];
  modelLocked: boolean;
  cycles: CycleSummary[];
  invoices: CycleInvoice[];
  sessions: CycleSession[];
  /** Enrollments the next open would bill. */
  candidates: CycleCandidate[];
  /** Overrides the draft's derived status and blockers. */
  draft: Partial<CycleDraft>;
  switchPreview: SwitchPreview;
  /** Error the next mutation of that kind answers, then cleared. */
  failNext: Partial<Record<"open" | "delete" | "invoice", Response>>;
}

function seedCycleStore(): CycleStore {
  return {
    tuition: { model: "cycle", session_count: 8, due_days: 7, remind_at: 3, unit_price: 150000 },
    step: 2,
    modelLocked: false,
    cycles: [],
    invoices: [],
    sessions: buildCycleSessions("2026-09-21", 24, null),
    candidates: [buildCycleCandidate()],
    draft: {},
    switchPreview: {
      allowed: true,
      coverage_until: null,
      running_cycle_no: null,
      blocking_dates: [],
      class_unit_price: 150000,
      price_mismatches: [],
      price_mode_options: ["apply_class_price", "keep"],
    },
    failNext: {},
  };
}

let cycleStore = seedCycleStore();

/** Resets the cycle class, then applies the test's own state. */
export function seedCycles(overrides: Partial<CycleStore> = {}): CycleStore {
  cycleStore = { ...seedCycleStore(), ...overrides };
  return cycleStore;
}

export function getCycleStore(): CycleStore {
  return cycleStore;
}

function statsOf(cycleId: string): CycleInvoiceStats {
  const stats = emptyCycleStats();
  for (const invoice of cycleStore.invoices) {
    if (invoice.cycle_id !== cycleId) continue;
    stats.count += 1;
    stats[invoice.status] += 1;
    if (invoice.status === "void") continue;
    if (invoice.status === "draft") {
      stats.draft_total += invoice.total_due;
      continue;
    }
    stats.total_due += invoice.total_due;
    stats.total_paid += invoice.paid_amount;
    stats.total_remaining += invoice.total_due - invoice.paid_amount;
  }
  return stats;
}

function summaryOf(cycle: CycleSummary): CycleSummary {
  const hasInvoices = cycleStore.invoices.some((invoice) => invoice.cycle_id === cycle.id);
  return hasInvoices ? { ...cycle, invoices: statsOf(cycle.id) } : cycle;
}

function detailOf(cycle: CycleSummary): CycleDetail {
  const invoices = cycleStore.invoices.filter((invoice) => invoice.cycle_id === cycle.id);
  const billed = new Set(invoices.map((invoice) => invoice.enrollment_id));
  return {
    cycle: summaryOf(cycle),
    class_name: cycleClassName,
    track: [],
    invoices,
    without_invoice: cycleStore.candidates.filter(
      (candidate) => !billed.has(candidate.enrollment_id),
    ),
  };
}

function latestCycle(): CycleSummary | undefined {
  return cycleStore.cycles
    .filter((cycle) => !cycle.frozen)
    .reduce<CycleSummary | undefined>(
      (latest, cycle) => (latest === undefined || cycle.no > latest.no ? cycle : latest),
      undefined,
    );
}

function notFound(): Response {
  return HttpResponse.json(fail("NOT_FOUND", "not found"), { status: 404 });
}

function takeFailure(kind: keyof CycleStore["failNext"]): Response | undefined {
  const failure = cycleStore.failNext[kind];
  delete cycleStore.failNext[kind];
  return failure;
}

function buildDraft(params: URLSearchParams): CycleDraft {
  const previous = latestCycle();
  const sessionCount =
    optionalInt(params.get("session_count")) ?? cycleStore.tuition.session_count ?? 8;
  const price = cycleStore.tuition.unit_price;
  const firstSession =
    params.get("first_session") ??
    (previous
      ? (cycleStore.sessions.find((entry) => entry.cycle_no === previous.no + 1)?.date ?? null)
      : (cycleStore.sessions.find((entry) => entry.status !== "cancelled")?.date ?? null));
  const counted = cycleStore.sessions.filter(
    (entry) => entry.status !== "cancelled" && firstSession !== null && entry.date >= firstSession,
  );
  const ok = counted.length >= sessionCount;
  const dueOn = firstSession ? addDaysIso(firstSession, cycleStore.tuition.due_days ?? 7) : null;
  return {
    kind: previous ? "next" : "first",
    cycle_no: (previous?.no ?? 0) + 1,
    status: ok ? "ok" : "schedule_too_short",
    first_session: firstSession,
    projected_end: ok ? (counted[sessionCount - 1]?.date ?? null) : null,
    session_count: sessionCount,
    available_sessions: counted.length,
    unit_price: price,
    due_on: dueOn,
    blocking_dates: [],
    first_allowed: null,
    students: cycleStore.candidates.map((candidate) => ({
      ...candidate,
      quantity: sessionCount,
      amount: sessionCount * price,
      due_on: dueOn ?? candidate.due_on,
      in_previous_cycle: previous ? candidate.in_previous_cycle : false,
    })),
    ...cycleStore.draft,
  };
}

/** Requests the cycle handlers received. */
export interface CycleRequestLog {
  opens: { classId: string; body: OpenCycleInput }[];
  deletes: string[];
  invoices: { cycleId: string; enrollmentId: string }[];
  switchPreviews: number[];
}

const cycleLog: CycleRequestLog = { opens: [], deletes: [], invoices: [], switchPreviews: [] };

export function getCycleRequestLog(): CycleRequestLog {
  return cycleLog;
}

export function resetCycleRequestLog() {
  cycleLog.opens = [];
  cycleLog.deletes = [];
  cycleLog.invoices = [];
  cycleLog.switchPreviews = [];
}

export const cycleHandlers = [
  http.get(`${API_URL}/classes/:id/cycles/draft`, ({ request }) =>
    HttpResponse.json(ok(buildDraft(new URL(request.url).searchParams))),
  ),
  http.get(`${API_URL}/classes/:id/cycles`, ({ params }) => {
    const body: ClassCycles = {
      class_id: String(params.id),
      tuition: cycleStore.tuition,
      step: cycleStore.step,
      model_locked: cycleStore.modelLocked,
      cycles: [...cycleStore.cycles].sort((a, b) => a.no - b.no).map(summaryOf),
    };
    return HttpResponse.json(ok(body));
  }),
  http.get(`${API_URL}/classes/:id/cycle-sessions`, ({ request }) => {
    const query = new URL(request.url).searchParams;
    const from = query.get("from") ?? "";
    const to = query.get("to") ?? "";
    if (!from || !to || to < from) {
      return HttpResponse.json(fail("VALIDATION_ERROR", "invalid window", { to: "invalid" }), {
        status: 422,
      });
    }
    return HttpResponse.json(
      ok(cycleStore.sessions.filter((entry) => entry.date >= from && entry.date <= to)),
    );
  }),
  http.get(`${API_URL}/classes/:id/tuition/switch-preview`, ({ request }) => {
    cycleLog.switchPreviews.push(
      Number(new URL(request.url).searchParams.get("default_unit_price")),
    );
    return HttpResponse.json(ok(cycleStore.switchPreview));
  }),
  http.post(`${API_URL}/classes/:id/cycles`, async ({ params, request }) => {
    const body = (await request.json()) as OpenCycleInput;
    const classId = String(params.id);
    cycleLog.opens.push({ classId, body });
    const failure = takeFailure("open");
    if (failure) return failure;
    const draft = buildDraft(
      new URLSearchParams({
        ...(body.first_session ? { first_session: body.first_session } : {}),
        ...(body.session_count ? { session_count: String(body.session_count) } : {}),
      }),
    );
    if (typeof body.cycle_no !== "number") {
      return HttpResponse.json(
        fail("VALIDATION_ERROR", "invalid cycle", { cycle_no: "required" }),
        { status: 422 },
      );
    }
    if (body.cycle_no !== draft.cycle_no) {
      return HttpResponse.json(fail("CYCLE_ALREADY_EXISTS", "the cycle is already open"), {
        status: 409,
      });
    }
    const cycle = buildCycleSummary({
      id: `cycle-${draft.cycle_no}`,
      class_id: classId,
      no: draft.cycle_no,
      session_count: draft.session_count,
      unit_price: draft.unit_price,
      anchor_start: draft.first_session ?? "2026-09-21",
      first: draft.first_session,
      last: draft.projected_end,
      remaining: draft.session_count,
      due_on: body.due_on ?? draft.due_on ?? "2026-09-28",
    });
    cycleStore.cycles.push(cycle);
    for (const student of draft.students) {
      if (!body.enrollment_ids.includes(student.enrollment_id)) continue;
      cycleStore.invoices.push(
        buildCycleInvoice({
          id: `invoice-${cycle.no}-${student.enrollment_id}`,
          cycle_id: cycle.id,
          enrollment_id: student.enrollment_id,
          student_id: student.student_id,
          student_name: student.student_name,
          quantity: student.quantity,
          unit_price: draft.unit_price,
          due_on: cycle.due_on,
        }),
      );
    }
    cycleStore.step = 3;
    return HttpResponse.json(ok(detailOf(cycle)), { status: 201 });
  }),
  http.get(`${API_URL}/billing-cycles/:id`, ({ params }) => {
    const cycle = cycleStore.cycles.find((item) => item.id === params.id);
    return cycle ? HttpResponse.json(ok(detailOf(cycle))) : notFound();
  }),
  http.delete(`${API_URL}/billing-cycles/:id`, ({ params }) => {
    const id = String(params.id);
    cycleLog.deletes.push(id);
    const failure = takeFailure("delete");
    if (failure) return failure;
    const cycle = cycleStore.cycles.find((item) => item.id === id);
    if (!cycle) return notFound();
    if (!cycle.can_delete) {
      return HttpResponse.json(
        fail("CYCLE_NOT_DELETABLE", "the cycle has issued invoices; void them or keep the cycle"),
        { status: 409 },
      );
    }
    cycleStore.cycles = cycleStore.cycles.filter((item) => item.id !== id);
    cycleStore.invoices = cycleStore.invoices.filter((invoice) => invoice.cycle_id !== id);
    if (cycleStore.cycles.length === 0) cycleStore.step = 2;
    return HttpResponse.json(ok({ deleted: true }));
  }),
  http.post(`${API_URL}/billing-cycles/:id/invoices`, async ({ params, request }) => {
    const cycleId = String(params.id);
    const body = (await request.json()) as { enrollment_id: string };
    cycleLog.invoices.push({ cycleId, enrollmentId: body.enrollment_id });
    const failure = takeFailure("invoice");
    if (failure) return failure;
    const cycle = cycleStore.cycles.find((item) => item.id === cycleId);
    if (!cycle) return notFound();
    const existing = cycleStore.invoices.find(
      (invoice) => invoice.cycle_id === cycleId && invoice.enrollment_id === body.enrollment_id,
    );
    if (existing) return HttpResponse.json(ok(existing));
    const candidate = cycleStore.candidates.find(
      (item) => item.enrollment_id === body.enrollment_id,
    );
    const invoice = buildCycleInvoice({
      id: `invoice-${cycle.no}-${body.enrollment_id}`,
      cycle_id: cycleId,
      enrollment_id: body.enrollment_id,
      student_id: candidate?.student_id ?? "student-new",
      student_name: candidate?.student_name ?? "Học sinh mới",
      quantity: candidate?.quantity ?? cycle.session_count,
      unit_price: cycle.unit_price,
      due_on: cycle.due_on,
    });
    cycleStore.invoices.push(invoice);
    return HttpResponse.json(ok(invoice), { status: 201 });
  }),
];

// --- Refunds ---
// One cycle enrollment's refund, as `billing.RefundService` answers it: the
// invoice of the cycle the end date falls in, the sessions left after that
// date at the cycle's unit price, and the payout the collected money allows.

export const REFUND_UNIT_PRICE = 200000;
export const REFUND_INVOICE_ID = "invoice-refund-cycle";

export const refundReasons: RefundReason[] = [
  { id: "reason-move", kind: "refund_reason", name: "Chuyển nhà" },
  { id: "reason-health", kind: "refund_reason", name: "Sức khoẻ" },
];

interface RefundStore {
  /** Six sessions around today; the ones after the end date are refunded. */
  sessionDates: string[];
  invoiceStatus: "draft" | "issued" | "partially_paid" | "paid";
  /** What was collected on the invoice. */
  paid: number;
  reasons: RefundReason[];
  /** Refused previews and creates answer this instead, while set. */
  previewError: { code: string; details?: unknown } | null;
  created: Refund | null;
}

function seedRefundStore(): RefundStore {
  const today = localTodayIso();
  return {
    sessionDates: [-9, -6, -2, 2, 5, 9].map((days) => addDaysIso(today, days)),
    invoiceStatus: "paid",
    paid: 6 * REFUND_UNIT_PRICE,
    reasons: refundReasons,
    previewError: null,
    created: null,
  };
}

let refundStore = seedRefundStore();

/** Resets the refund side, then applies the test's own state. */
export function seedRefunds(overrides: Partial<RefundStore> = {}): RefundStore {
  refundStore = { ...seedRefundStore(), ...overrides };
  return refundStore;
}

export function getRefundStore(): RefundStore {
  return refundStore;
}

/** Requests the refund handlers received. */
export interface RefundRequestLog {
  previews: { enrollmentId: string; endedOn: string | null }[];
  creates: { enrollmentId: string; body: CreateRefundInput }[];
  discards: string[];
}

const refundLog: RefundRequestLog = { previews: [], creates: [], discards: [] };

export function getRefundRequestLog(): RefundRequestLog {
  return refundLog;
}

export function resetRefundRequestLog() {
  refundLog.previews = [];
  refundLog.creates = [];
  refundLog.discards = [];
}

function refundTotalDue(): number {
  return refundStore.sessionDates.length * REFUND_UNIT_PRICE;
}

function buildRefundPreview(enrollmentId: string, endedOn: string): RefundPreview {
  const remaining = refundStore.sessionDates.filter((date) => date > endedOn).length;
  const suggested = remaining * REFUND_UNIT_PRICE;
  const totalDue = refundTotalDue();
  const today = localTodayIso();
  return {
    enrollment_id: enrollmentId,
    enrollment_ended_on: null,
    invoice_id: REFUND_INVOICE_ID,
    invoice_status: refundStore.invoiceStatus === "draft" ? "issued" : refundStore.invoiceStatus,
    cycle_id: "cycle-refund",
    cycle_no: 2,
    ended_on: endedOn,
    today,
    backdated: endedOn < today,
    remaining_sessions: remaining,
    unit_price: REFUND_UNIT_PRICE,
    suggested_amount: suggested,
    max_amount: totalDue,
    total_due: totalDue,
    paid: refundStore.paid,
    new_total: totalDue - suggested,
    payout: refundPayout(suggested, refundStore.paid, totalDue),
  };
}

/** The 409 the API answers before any refund math, or null when the refund may go ahead. */
function refundRefusal(): Response | null {
  if (refundStore.previewError) {
    const { code, details } = refundStore.previewError;
    return HttpResponse.json(fail(code, "refund refused", undefined, details), { status: 409 });
  }
  if (refundStore.invoiceStatus === "draft") {
    return HttpResponse.json(
      fail("REFUND_DRAFT_INVOICE", "invoice is a draft", undefined, {
        invoice_id: REFUND_INVOICE_ID,
      }),
      { status: 409 },
    );
  }
  if (refundStore.created) {
    return HttpResponse.json(
      fail("REFUND_EXISTS", "refund exists", undefined, { invoice_id: REFUND_INVOICE_ID }),
      { status: 409 },
    );
  }
  return null;
}

function refundInvalid(fields: Record<string, string>) {
  return HttpResponse.json(fail("VALIDATION_ERROR", "validation failed", fields), { status: 422 });
}

export const refundHandlers = [
  http.get(`${API_URL}/enrollments/:id/refund-preview`, ({ params, request }) => {
    const enrollmentId = String(params.id);
    const endedOn = new URL(request.url).searchParams.get("ended_on");
    refundLog.previews.push({ enrollmentId, endedOn });
    const refused = refundRefusal();
    if (refused) return refused;
    return HttpResponse.json(ok(buildRefundPreview(enrollmentId, endedOn ?? localTodayIso())));
  }),

  http.post(`${API_URL}/enrollments/:id/refund`, async ({ params, request }) => {
    const enrollmentId = String(params.id);
    const body = (await request.json()) as CreateRefundInput;
    refundLog.creates.push({ enrollmentId, body });
    const refused = refundRefusal();
    if (refused) return refused;
    const preview = buildRefundPreview(enrollmentId, body.ended_on);
    const reason = refundStore.reasons.find((item) => item.id === body.reason_item_id);
    if (!reason) return refundInvalid({ reason_item_id: "Lý do hoàn không còn trong danh mục" });
    if (body.amount < 0 || body.amount > preview.max_amount) {
      return refundInvalid({ amount: "must be between 0 and the tuition line" });
    }
    const noteRequired = body.amount !== preview.suggested_amount || preview.backdated;
    if (noteRequired && !body.note) return refundInvalid({ note: "Ghi rõ lý do" });
    const payout = refundPayout(body.amount, refundStore.paid, preview.total_due);
    const totalDue = preview.total_due - body.amount;
    const paid = refundStore.paid - payout;
    const refund: Refund = {
      id: "refund-created",
      invoice_id: REFUND_INVOICE_ID,
      cycle_id: preview.cycle_id,
      enrollment_id: enrollmentId,
      reason_item_id: reason.id,
      reason_name: reason.name,
      ended_on: body.ended_on,
      remaining_sessions: preview.remaining_sessions,
      suggested_amount: preview.suggested_amount,
      amount: body.amount,
      note: body.note,
      adjustment_id: body.amount > 0 ? "adjustment-refund" : null,
      payout_payment_id: payout > 0 ? "payment-refund-payout" : null,
      payout_amount: payout > 0 ? payout : null,
      payout_state: payout > 0 ? "live" : "none",
      created_by: "teacher-owner",
      created_at: new Date().toISOString(),
      cancelled_at: null,
      cancelled_by: null,
      can_record_payout: false,
      can_cancel: payout === 0,
    };
    refundStore.created = refund;
    return HttpResponse.json(
      ok({
        refund,
        invoice: {
          id: REFUND_INVOICE_ID,
          status:
            totalDue > 0 && paid >= totalDue ? "paid" : paid > 0 ? "partially_paid" : "issued",
          total_due: totalDue,
          paid_amount: paid,
        },
      }),
      { status: 201 },
    );
  }),

  http.get(`${API_URL}/billing-catalog`, ({ request }) => {
    const kind = new URL(request.url).searchParams.get("kind");
    return HttpResponse.json(ok(kind === "refund_reason" || !kind ? refundStore.reasons : []));
  }),

  // The draft the refund was refused on is deleted through the invoice route;
  // with it gone the cycle has no invoice for the student.
  http.delete(`${API_URL}/invoices/:id`, ({ params }) => {
    const invoiceId = String(params.id);
    refundLog.discards.push(invoiceId);
    if (invoiceId !== REFUND_INVOICE_ID || refundStore.invoiceStatus !== "draft") {
      return HttpResponse.json(fail("NOT_FOUND", "invoice not found"), { status: 404 });
    }
    refundStore.previewError = { code: "REFUND_NO_INVOICE" };
    return new HttpResponse(null, { status: 204 });
  }),
];

/** The tuition save answers with the class; this is the part the card reads. */
export const tuitionHandlers = [
  ...tuitionPreviewHandlers,
  ...cycleHandlers,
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
